// Date-only reminders keep the written civil date. Exact approval values
// preserve fractional seconds and distinguish repeated wall times at a DST fold.
export function formatMoment(value, zone, style = "medium", exact = false) {
  if (!value) return "";
  const dayOnly = /^\d{4}-\d\d-\d\d$/.test(value);
  const when = new Date(dayOnly ? value + "T12:00:00Z" : value);
  const formatter = new Intl.DateTimeFormat(undefined, {
    dateStyle: style,
    timeStyle: dayOnly ? undefined : exact ? "medium" : "short",
    timeZone: dayOnly ? "UTC" : zone,
  });
  if (dayOnly) return formatter.format(when);
  if (!exact) return formatter.format(when) + " " + zone;
  const fraction = (value.match(/:\d{2}\.(\d+)/)?.[1] || "").replace(/0+$/, "");
  const time = formatter
    .formatToParts(when)
    .map((p) =>
      p.type === "second" && fraction ? p.value + "." + fraction : p.value,
    )
    .join("");
  const offset = new Intl.DateTimeFormat("en", {
    timeZone: zone,
    timeZoneName: "shortOffset",
  })
    .formatToParts(when)
    .find((p) => p.type === "timeZoneName").value;
  return time + " " + zone + (zone === "UTC" ? "" : " (" + offset + ")");
}

export function formatDefaultWarning(value, zone) {
  const when = new Date(value);
  const clock = new Intl.DateTimeFormat("en-GB", {
    timeStyle: "medium",
    hourCycle: "h23",
    timeZone: zone,
  }).format(when);
  if (clock !== "00:00:00" || /\.\d*[1-9]/.test(value))
    return formatMoment(value, zone, "medium", true);
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeZone: zone,
  }).format(when);
}
