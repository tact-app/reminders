import { bounds, dayLength, firstDay, nextDay, noon, records, status } from "../public/week.mjs";
const cases = [];
for (const original of records) {
  for (const record of [original, { ...original, due: nextDay(original.due) }]) {
    const { start, warn, due } = bounds(record);
    const times = new Set();
    for (const boundary of [start, warn, due]) {
      times.add(boundary - 1000);
      times.add(boundary);
      times.add(boundary + 1000);
    }
    for (let day = -1; day <= 8; day++) {
      times.add(firstDay + day * dayLength);
      times.add(noon(day));
      times.add(firstDay + (day + 1) * dayLength - 1000);
    }
    for (const at of times)
      cases.push({
        record,
        at: new Date(at).toISOString(),
        signal: status(record, at),
        start,
        due,
      });
  }
}
process.stdout.write(JSON.stringify(cases));
