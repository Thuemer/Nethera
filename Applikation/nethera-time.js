// Legacy LeoCloud telemetry timestamps omit their UTC offset. Never interpret
// those server timestamps in the browser's local timezone or add a fixed hour.
const NetheraTime = (() => {
  const zone = 'Europe/Vienna';
  function parse(value) {
    if (typeof value === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d(?:\.\d+)?)?$/.test(value)) value += 'Z';
    return new Date(value);
  }
  function format(value, options = {}) {
    const date = parse(value);
    return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('de-AT', {...options, timeZone: zone});
  }
  function minutesNow() {
    const parts = new Intl.DateTimeFormat('en-GB', {timeZone:zone, hour:'2-digit', minute:'2-digit', hourCycle:'h23'}).formatToParts(new Date());
    return Number(parts.find(p=>p.type==='hour').value)*60+Number(parts.find(p=>p.type==='minute').value);
  }
  return {parse, format, minutesNow, zone};
})();
if (typeof module !== 'undefined') module.exports = NetheraTime;
