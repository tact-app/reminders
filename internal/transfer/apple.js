// Run by osascript -l JavaScript. Read one JSON request from stdin to keep
// private reminder text out of process arguments.
function iso(value) {
  return value instanceof Date ? value.toISOString() : ""
}

function day(value) {
  if (!(value instanceof Date)) return ""
  const pad = n => String(n).padStart(2, "0")
  return value.getFullYear() + "-" + pad(value.getMonth() + 1) + "-" + pad(value.getDate())
}

// EventKit documents that omitted time components make an EKReminder all day.
// JXA represents NSInteger (including NSDateComponentUndefined) as a string.
function dueFromComponents(c, instant, undefinedComponent) {
  const missing = v => String(v) === String(undefinedComponent)
  if ([c.hour, c.minute, c.second].every(missing)) {
    const pad = n => String(n).padStart(2, "0")
    return String(c.year).padStart(4, "0") + "-" + pad(c.month) + "-" + pad(c.day)
  }
  return iso(instant)
}

function nativeDates() {
  let store, authorized
  function ready() {
    if (authorized !== undefined) return authorized
    ObjC.import("EventKit")
    store = $.EKEventStore.alloc.init
    const entity = $.EKEntityTypeReminder
    const status = Number($.EKEventStore.authorizationStatusForEntityType(entity))
    if (status === 0) {
      let completed = false
      const callback = ObjC.block("void", ["bool", "id"], granted => {
        authorized = Number(granted) === 1
        completed = true
      })
      if (store.respondsToSelector("requestFullAccessToRemindersWithCompletion:")) {
        store.requestFullAccessToRemindersWithCompletion(callback)
      } else {
        store.requestAccessToEntityTypeCompletion(entity, callback)
      }
      const deadline = Date.now() + 90000
      while (!completed && Date.now() < deadline) {
        $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.05))
      }
      if (!completed) authorized = false
    } else {
      // Full access retains the numeric value of EKAuthorizationStatusAuthorized.
      authorized = status === Number($.EKAuthorizationStatusAuthorized)
    }
    return authorized
  }
  function resolve(nativeID, instant) {
    if (!ready()) return ""
    // Reminders' scripting IDs commonly use x-apple-reminder://<UUID>.
    // Consult only the selected row. No title matching and no unscoped fetch.
    const id = nativeID.replace(/^x-apple-reminder:\/\//i, "")
    let item = store.calendarItemWithIdentifier(id)
    if (item.isNil()) {
      const matches = store.calendarItemsWithExternalIdentifier(id)
      if (Number(matches.count) !== 1) return ""
      item = matches.objectAtIndex(0)
    }
    if (!item.isKindOfClass($.EKReminder)) return ""
    const c = item.dueDateComponents
    if (c.isNil()) return ""
    return dueFromComponents(c, instant, $.NSDateComponentUndefined)
  }
  return {resolve, ready}
}

function readReminder(reminder, dates) {
  const p = reminder.properties()
  if (!p.id || typeof p.name !== "string") throw Error("Apple returned an unreadable reminder")
  const unsupported = []
  if (p.flagged) unsupported.push("flagged")
  if (p.priority) unsupported.push("priority")
  if (iso(p.remindMeDate)) unsupported.push("remind me date")
  let due = iso(p.dueDate) || day(p.alldayDueDate)
  let issue = ""
  if (iso(p.dueDate) && day(p.alldayDueDate)) {
    due = dates.resolve(p.id, p.dueDate)
    if (!due) issue = "ambiguous Apple date: check Reminders privacy access and retry, or use an exchange with an explicit date"
  }
  return {
    id: p.id, title: p.name, notes: p.body || "", due, read_issue: issue,
    completed: Boolean(p.completed), completed_at: iso(p.completionDate), unsupported,
  }
}

function inventory(rows) {
  // Compare the shared fields and the native IDs under a fresh read. Go's
  // optional empty fields and AppleScript's missing values compare equally.
  return JSON.stringify(rows.map(r => JSON.stringify([
    r.id, r.title, r.notes || "", r.due || "", Boolean(r.completed),
    r.completed_at || "", r.unsupported || [], r.read_issue || "",
  ])).sort())
}

function perform(request, app, dates) {
  const matches = app.lists.whose({name: request.list})()
  if (matches.length !== 1) throw Error("Expected one Apple list named " + request.list + ", found " + matches.length)
  const list = matches[0]
  const id = list.id()
  const read = r => readReminder(r, dates)
  const all = list.reminders().map(read)
  if (request.operation === "read") return {version: 1, list_id: id, reminders: all}
  if (request.operation !== "add") throw Error("Unknown transfer operation")
  if (request.expected.list_id !== id || inventory(request.expected.reminders) !== inventory(all)) {
    throw Error("The Apple list changed during planning. Run a fresh plan.")
  }
  if (request.records.length && !dates.ready()) {
    throw Error("Allow Reminders privacy access to verify all-day and timed dates before export.")
  }
  for (const r of request.records) {
    const suffix = "[tact-reminders:" + r.id.slice("tact:".length) + "]"
    const properties = {name: r.title, body: r.notes ? r.notes + "\n\n" + suffix : suffix}
    if (r.due.length === 10) {
      const parts = r.due.split("-").map(Number)
      // Use the local civil date, including across daylight-saving transitions.
      const value = new Date(0)
      value.setHours(12, 0, 0, 0)
      value.setFullYear(parts[0], parts[1] - 1, parts[2])
      properties.alldayDueDate = value
    } else {
      properties.dueDate = new Date(r.due)
    }
    if (r.completed) {
      properties.completed = true
      if (r.completed_at) properties.completionDate = new Date(r.completed_at)
    }
    // The marker and content travel in the same create event. A retry can
    // recognize a successful create even if osascript lost its reply.
    list.reminders.push(app.Reminder(properties))
  }
  return {version: 1, list_id: id, reminders: list.reminders().map(read)}
}

function run() {
  ObjC.import("Foundation")
  const data = $.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile
  const raw = ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding))
  return JSON.stringify(perform(JSON.parse(raw), Application("com.apple.reminders"), nativeDates()))
}
