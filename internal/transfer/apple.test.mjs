import assert from 'node:assert/strict'
import { readFileSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import vm from 'node:vm'
import { execFileSync } from 'node:child_process'
import test from 'node:test'

const bridge = fileURLToPath(new URL('apple.js', import.meta.url))
const {perform, dueFromComponents} = vm.runInNewContext(readFileSync(bridge, 'utf8') + '\n;({ perform, dueFromComponents })', {Date})
const run = (request, app, dates = {ready: () => true}) => JSON.parse(JSON.stringify(perform(request, app, dates)))

function fakeApple(initial) {
  const rows = [...initial]
  const reminders = () => rows.map(props => ({properties: () => props}))
  reminders.push = props => rows.push({...props, id: 'native-' + rows.length})
  const list = {id: () => 'test-list-1', reminders}
  const app = {lists: {whose: ({name}) => () => name === 'Fixture' ? [list] : []}, Reminder: props => props}
  return {rows, app}
}

test('read only the selected list and preserve civil dates, exact midnight and exposed losses', () => {
  const {app} = fakeApple([
    {id: 'a', name: 'Date only', alldayDueDate: new Date(2027, 2, 14, 12), flagged: true},
    {id: 'b', name: 'Timed', dueDate: new Date('2027-03-14T00:00:00Z'), priority: 5},
  ])
  const doc = run({operation: 'read', list: 'Fixture'}, app)
  assert.equal(doc.list_id, 'test-list-1')
  assert.equal(doc.reminders[0].due, '2027-03-14')
  assert.deepEqual(doc.reminders[0].unsupported, ['flagged'])
  assert.equal(doc.reminders[1].due, '2027-03-14T00:00:00.000Z')
  assert.deepEqual(doc.reminders[1].unsupported, ['priority'])
  assert.throws(() => run({operation: 'read', list: 'Elsewhere'}, app), /found 0/)
})

test('create a reminder and marker together and verify list identity before appending', () => {
  const {app, rows} = fakeApple([])
  const before = run({operation: 'read', list: 'Fixture'}, app)
  const uid = '7e77d305-3661-4f65-b1a8-172bd7e506cb'
  const rec = {id: 'tact:'+uid, title: 'One', notes: 'literal "text"\nline', due: '2027-03-14', completed: true, completed_at: '2027-03-14T12:00:00Z'}
  const request = {operation:'add', list:'Fixture', expected:before, records:[rec]}
  assert.throws(() => run({...request, expected:{...before, list_id:'replaced'}}, app), /changed/)
  assert.throws(() => run(request, app, {ready: () => false}), /privacy access/)
  assert.equal(rows.length, 0)
  const result = run(request, app)
  assert.equal(result.reminders[0].due, '2027-03-14')
  assert.equal(result.reminders[0].completed_at, '2027-03-14T12:00:00.000Z')
  assert.equal(rows[0].body, rec.notes + '\n\n[tact-reminders:'+uid+']')
  assert.equal(rows[0].dueDate, undefined)
  assert.throws(() => run(request, app), /changed/)
  assert.equal(rows.length, 1)
})

test('compile the embedded source with the system JXA compiler', {skip: process.platform !== 'darwin'}, () => {
  const dir = mkdtempSync(join(tmpdir(), 'tact-apple-bridge-'))
  try { execFileSync('/usr/bin/osacompile', ['-l','JavaScript','-o',join(dir,'transfer.scpt'),bridge]) }
  finally { rmSync(dir,{recursive:true,force:true}) }
})

test('dual scripting aliases need native components for a day, true midnight or an unresolved ID', () => {
  const instant = new Date('2027-03-14T00:00:00Z')
  const {app} = fakeApple(['day','midnight','unknown'].map(id => ({id,name:id,dueDate:instant,alldayDueDate:instant})))
  const missing = '9223372036854775807'
  const dates = {resolve: (id, stamp) => {
    if (id === 'unknown') return ''
    const c = {year:2027, month:3, day:14, hour:id === 'day' ? missing : '0', minute:missing, second:missing}
    return dueFromComponents(c, stamp, missing)
  }}
  const doc = run({operation:'read',list:'Fixture'}, app, dates)
  assert.deepEqual(doc.reminders.map(r => r.due), ['2027-03-14','2027-03-14T00:00:00.000Z',''])
  assert.match(doc.reminders[2].read_issue, /ambiguous Apple date/)
})

test('real Foundation date components retain the difference without opening any reminder store', {skip: process.platform !== 'darwin'}, () => {
  const program = readFileSync(bridge, 'utf8') + `
    function run() {
      ObjC.import("EventKit")
      const c = $.NSDateComponents.alloc.init
      c.year = 2027; c.month = 3; c.day = 14
      const midnight = new Date("2027-03-14T00:00:00Z")
      const day = dueFromComponents(c, midnight, $.NSDateComponentUndefined)
      c.hour = 0; c.minute = 0; c.second = 0
      return JSON.stringify([day, dueFromComponents(c, midnight, $.NSDateComponentUndefined)])
    }`
  const result = execFileSync('/usr/bin/osascript', ['-l','JavaScript','-e',program],{encoding:'utf8'})
  assert.deepEqual(JSON.parse(result), ['2027-03-14','2027-03-14T00:00:00.000Z'])
})
