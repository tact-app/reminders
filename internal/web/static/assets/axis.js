// Ticks use the service timezone. Calendar midnights can be 23 or 25 hours
// apart; their positions still use instants on the same axis as the windows.
export function timeTicks(left, right, zone) {
  const dayMs = 86400000,
    span = right - left;
  const formatDate = new Intl.DateTimeFormat("sv-SE", {
    timeZone: zone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });
  const formatDay = new Intl.DateTimeFormat(undefined, {
    timeZone: zone,
    day: "numeric",
    month: "short",
  });
  const formatMonth = new Intl.DateTimeFormat(undefined, {
    timeZone: zone,
    month: "short",
    year: "2-digit",
  });
  const formatTime = new Intl.DateTimeFormat(undefined, {
    timeZone: zone,
    hour: "numeric",
    minute: "2-digit",
  });
  const ticks = [];
  const add = (at, label) => {
    if (at >= left && at <= right)
      ticks.push({ at, label, offset: (100 * (at - left)) / span });
  };
  if (span < 2 * dayMs) {
    const step = Math.max(1, Math.ceil(span / (6 * 3600000))) * 3600000;
    for (let at = Math.ceil(left / step) * step; at < right; at += step)
      add(at, formatTime.format(at));
    return ticks;
  }
  function midnight(day) {
    const target = new Date(day).toISOString().slice(0, 10);
    let low = day - dayMs,
      high = day + dayMs;
    while (high - low > 1) {
      const mid = Math.floor((low + high) / 2);
      if (formatDate.format(mid) < target) low = mid;
      else high = mid;
    }
    return high;
  }
  const first = Date.parse(formatDate.format(left) + "T00:00:00Z"),
    last = Date.parse(formatDate.format(right) + "T00:00:00Z");
  if (span < 80 * dayMs) {
    const step = span <= 16 * dayMs ? 1 : span <= 40 * dayMs ? 7 : 14;
    let start = first;
    if (step >= 7) start += ((8 - new Date(first).getUTCDay()) % 7) * dayMs;
    for (let day = start; day <= last; day += step * dayMs) {
      const at = midnight(day);
      const label =
        step === 1 && span > 8 * dayMs && new Date(day).getUTCDate() !== 1
          ? String(new Date(day).getUTCDate())
          : formatDay.format(at);
      if (step === 1) {
        const next = midnight(day + dayMs);
        if (at >= left && at < right)
          ticks.push({
            at,
            label,
            offset: (100 * (at - left)) / span,
            labelOffset:
              (100 * ((at + Math.min(right, next)) / 2 - left)) / span,
          });
      } else add(at, label);
    }
  } else {
    const d = new Date(first);
    d.setUTCDate(1);
    const months = Math.max(1, Math.ceil(span / (8 * 30 * dayMs)));
    while (+d <= last) {
      const at = midnight(+d);
      add(at, formatMonth.format(at));
      d.setUTCMonth(d.getUTCMonth() + months);
    }
  }
  return ticks;
}

// Both charts use the same warning mark even though one axis measures calendar
// days and the other measures elapsed time. Coordinates are in the caller's units.
export function markWarning(bar, start, end, warn) {
  if (!Number.isFinite(warn) || start >= end || warn >= end) return;
  const part = document.createElement("i");
  part.className = "warn-part";
  part.style.left = 100 * Math.max(0, (warn - start) / (end - start)) + "%";
  bar.append(part);
}
