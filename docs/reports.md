# Inspection reports

Logs → **Open printable report** builds a report for any date range (a week by
default) in English, Spanish or Chinese, in °F or °C. Print it, or choose
*Save as PDF* in the print dialog to email it. From the command line:

```bash
holdtemp report -from 2026-12-01 -to 2026-12-07 -lang es -o report.html
holdtemp report -csv readings -o readings.csv
```

## What it contains

1. **Refrigeration and hot-holding units** — one table per sensor-monitored
   unit, one row per day: the reading closest to each scheduled check time
   (`report.check_times`, 08:00 / 14:00 / 20:00 by default), the day's low and
   high, how long it was out of range and how many alarms opened. Values out of
   range are bold with a ▲ so they survive black-and-white printing.
2. **Manual temperature checks** — every check with time, unit or food, kind,
   temperature, limit, OK/FAIL, corrective action and initials.
3. **Cooling log** — item, start time and temperature, the temperature at the
   2-hour mark, when it reached 70 °F and 41 °F (with elapsed time), result,
   corrective action and everyone who logged a temperature.
4. **Alarms and corrective actions** — what went wrong, from–to, duration,
   worst temperature, who handled it and what they did.
5. A signature block for the person in charge.

Every entry is time-stamped by the hub when it is made; there is no way to
type a past time. This is what makes an automatic log more credible than a
clipboard filled in before an inspection.

## Your health department's format

Many health departments publish their own temperature and cooling log forms.
The data is the same; only the layout differs. Copy
[`internal/report/report.html.tmpl`](../internal/report/report.html.tmpl),
change it, and point `report.template` at your file:

```yaml
report:
  template: /etc/holdtemp/county-form.html.tmpl
```

The template is Go's [`html/template`](https://pkg.go.dev/html/template).
`{{t "report.title"}}` gives a translated label. The data (all values are
already formatted in the report's language and unit):

| Field | Contents |
|---|---|
| `.Kitchen`, `.Period`, `.Generated`, `.Footer` | header text |
| `.CheckTimes` | `["08:00", "14:00", "20:00"]` |
| `.Stats` | `.Units .Readings .Excursions .Checks .FailedChecks .Batches .FailedBatches` |
| `.Units` | `.Name .Kind .Limit .Sensor .Days` — each day: `.Date .At` (cells with `.Text .Bad`) `.Low .High .OutOfRange .Alarms .NoData` |
| `.Checks` | `.Date .Time .Item .Kind .Temp .Limit .OK .Action .Staff .Note` |
| `.Cooling` | `.Item .Profile .Date .Start .StartTemp .At2h .Reached1 .Reached2 .Status .Passed .Failed .Action .Staff .Note` |
| `.Alerts` | `.Subject .Problem .From .To .Duration .Worst .AckedBy .Action .Note .Ongoing` |

If you make a template for your county or city, please consider contributing
it so other kitchens nearby can use it.
