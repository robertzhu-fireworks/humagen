import { defaultCopy } from "@humagen/components";

/**
 * Schedule expressions in words. A schedule's expression is cron, read in
 * the schedule's own time zone (UTC for one made before zones): minute hour
 * day month weekday. The words are the copy table's.
 */

const words = defaultCopy.schedules.when;

/**
 * A cron expression in words, for the common shapes: "Weekdays at 9:00 UTC".
 * A time of day is read in `zone`, which the words name after it: UTC when
 * it is left out, as a schedule made before zones is read, and no zone when
 * it is "" (a quick pick, whose zone the form shows beside it). Every other
 * shape is the expression itself.
 */
export function inWords(expression: string, zone = "UTC"): string {
  const [min, hour, dom, month, dow, ...rest] = expression.trim().split(/\s+/);
  const num = (s?: string) => s !== undefined && /^\d+$/.test(s);
  if (rest.length > 0 || dom !== "*" || month !== "*") return expression;
  if (min === "*" && hour === "*" && dow === "*") return words.everyMinute;
  if (!num(min) || Number(min) > 59) return expression;
  if (hour === "*" && dow === "*")
    return Number(min) === 0 ? words.hourly : words.hourlyAt(Number(min));
  if (!num(hour) || Number(hour) > 23) return expression;
  // The hour as people say it, "9:00" and "17:30", the minute in two digits.
  const at = `${Number(hour)}:${String(Number(min)).padStart(2, "0")}`;
  if (dow === "*") return words.daily(at, zone);
  if (num(dow) && Number(dow) <= 7) return words.weekly(Number(dow) % 7, at, zone);
  if (dow === "1-5") return words.weekdays(at, zone);
  if (dow === "0,6" || dow === "6,0") return words.weekends(at, zone);
  return expression;
}

/**
 * The values one field of an expression allows, by the server's grammar: a
 * comma list of `*`, `*` with a step, a value, or a range with an optional
 * step. Undefined when the server would refuse the field, as it refuses a
 * name such as MON, a single value with a step, or a range that runs
 * backwards.
 */
function values(spec: string, lo: number, hi: number): Set<number> | undefined {
  const out = new Set<number>();
  for (const item of spec.split(",")) {
    const m = /^(?:(\*)|(\d+)(?:-(\d+))?)(?:\/(\d+))?$/.exec(item);
    if (!m) return undefined;
    const [, star, first, last, step] = m;
    if (step !== undefined && !star && last === undefined) return undefined;
    const from = star ? lo : Number(first);
    const to = star ? hi : last !== undefined ? Number(last) : from;
    const by = step !== undefined ? Number(step) : 1;
    if (from < lo || to > hi || from > to || by < 1) return undefined;
    for (let v = from; v <= to; v += by) out.add(v);
  }
  return out;
}

/**
 * How many times a schedule runs on a day it runs, its minutes times its
 * hours, so the form can show what it costs before it is made: 1 for
 * "0 9 * * 1-5", 1,440 for every minute. Undefined for an expression the
 * server would refuse.
 */
export function runsADay(expression: string): number | undefined {
  const parts = expression.trim().split(/\s+/);
  if (parts.length !== 5) return undefined;
  const [min = "", hour = "", dom = "", month = "", dow = ""] = parts;
  const minutes = values(min, 0, 59);
  const hours = values(hour, 0, 23);
  if (!minutes || !hours) return undefined;
  if (!values(dom, 1, 31) || !values(month, 1, 12) || !values(dow, 0, 7)) return undefined;
  return minutes.size * hours.size;
}

/**
 * The quick picks offered when making a schedule, each named in words with
 * no zone, which the form shows beside them: the common choice first, and
 * every minute, the one that runs most, last.
 */
export const presets: { label: string; expression: string }[] = [
  "0 9 * * 1-5",
  "0 9 * * *",
  "0 * * * *",
  "* * * * *",
].map((expression) => ({
  expression,
  label: inWords(expression, ""),
}));
