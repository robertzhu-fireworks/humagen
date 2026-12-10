import assert from "node:assert/strict";
import { test } from "node:test";
import { defaultCopy } from "@humagen/components";
import { inWords, presets, runsADay } from "./cron.ts";
import { recapCron } from "./recap.ts";

test("inWords: a project's weekly recap reads as a day and a time, not as cron", () => {
  assert.equal(inWords("9 8 * * 1"), "Mondays at 8:09 UTC");
  assert.match(inWords(recapCron("Globex")), /^Mondays at 8:\d\d UTC$/);
});

test("inWords: the common shapes are words, the hour as people say it", () => {
  assert.equal(inWords("0 9 * * 1-5"), "Weekdays at 9:00 UTC");
  assert.equal(inWords("30 17 * * 1-5"), "Weekdays at 17:30 UTC");
  assert.equal(inWords("0 10 * * 0,6"), "Weekends at 10:00 UTC");
  assert.equal(inWords("15 6 * * *"), "Daily at 6:15 UTC");
  assert.equal(inWords("5 0 * * *"), "Daily at 0:05 UTC");
  assert.equal(inWords("5 * * * *"), "Hourly at minute 5");
  assert.equal(inWords("0 12 * * 0"), "Sundays at 12:00 UTC");
  assert.equal(inWords("0 12 * * 7"), "Sundays at 12:00 UTC", "7 is Sunday too");
});

test("inWords: a time of day names the schedule's own zone, and a quick pick none", () => {
  assert.equal(inWords("0 9 * * 1-5", "America/Vancouver"), "Weekdays at 9:00 America/Vancouver");
  assert.equal(inWords("17 8 * * 1", "Europe/Paris"), "Mondays at 8:17 Europe/Paris");
  assert.equal(inWords("0 9 * * 1-5", ""), "Weekdays at 9:00");
  // A schedule made before zones is read in UTC, as one with no zone is.
  assert.equal(inWords("0 9 * * *", undefined), "Daily at 9:00 UTC");
  // Hourly and every minute are the same in every zone, so they name none.
  assert.equal(inWords("0 * * * *", "Asia/Tokyo"), "Hourly");
  assert.equal(inWords("* * * * *", "Asia/Tokyo"), "Every minute");
});

test("inWords: anything else is shown as written", () => {
  for (const e of [
    "*/5 * * * *",
    "0 9 1 * *",
    "0 9 * 1 *",
    "0 9 * * 1,3",
    "0 25 * * *",
    "75 * * * *",
    "0 9 * * * 2027",
    "nonsense",
  ])
    assert.equal(inWords(e, "America/Vancouver"), e);
});

test("inWords: the words are the copy table's, so a host that changes them changes these", () => {
  const when = defaultCopy.schedules.when;
  assert.equal(inWords("9 8 * * 1"), when.weekly(1, "8:09"));
  assert.equal(inWords("0 9 * * 1-5"), when.weekdays("9:00"));
  assert.equal(inWords("0 10 * * 0,6"), when.weekends("10:00"));
  assert.equal(inWords("15 6 * * *"), when.daily("6:15"));
  assert.equal(inWords("15 6 * * *", "Asia/Tokyo"), when.daily("6:15", "Asia/Tokyo"));
  assert.equal(inWords("5 * * * *"), when.hourlyAt(5));
  assert.equal(inWords("0 * * * *"), when.hourly);
  assert.equal(inWords("* * * * *"), when.everyMinute);
});

test("presets: the quick picks start on weekdays at 9:00 and end on every minute, named with no zone", () => {
  assert.deepEqual(
    presets.map((p) => p.label),
    ["Weekdays at 9:00", "Daily at 9:00", "Hourly", "Every minute"],
  );
  for (const p of presets) assert.equal(p.label, inWords(p.expression, ""));
});

test("runsADay: a schedule's runs on a day it runs, so its cost shows", () => {
  assert.equal(runsADay("* * * * *"), 1440);
  assert.equal(runsADay("0 * * * *"), 24);
  assert.equal(runsADay("0 9 * * *"), 1);
  assert.equal(runsADay("0 9 * * 1-5"), 1);
  assert.equal(runsADay("17 8 * * 1"), 1);
  assert.equal(runsADay("*/5 * * * *"), 288);
  assert.equal(runsADay("0,30 9-17 * * 1-5"), 18);
  assert.equal(runsADay("0 9-17/4 * * *"), 3);
  assert.equal(runsADay(" 0  9 * * 7 "), 1);
});

test("runsADay: an expression the server would refuse has none", () => {
  for (const e of [
    "",
    "nonsense",
    "0 9 * *",
    "0 9 * * * 2027",
    "60 * * * *",
    "0 24 * * *",
    "0 9 0 * *",
    "0 9 * 13 *",
    "0 9 * * 8",
    "0 9 * * MON-FRI",
    "5/15 * * * *",
    "0 17-9 * * *",
    "*/0 * * * *",
    "0,,5 * * * *",
  ])
    assert.equal(runsADay(e), undefined, e);
});

test("runsADay: the words count runs, one or many", () => {
  const runs = defaultCopy.schedules.runsADay;
  assert.equal(runs(1), "1 run a day");
  assert.equal(runs(24), "24 runs a day");
  assert.equal(runs(1440), "1,440 runs a day");
  const hint = defaultCopy.schedules.whenHint;
  assert.equal(hint("Weekdays at 9:00", runs(1)), "Weekdays at 9:00, 1 run a day");
  assert.equal(hint(undefined, runs(288)), "288 runs a day");
  assert.equal(hint(undefined, undefined), "");
});
