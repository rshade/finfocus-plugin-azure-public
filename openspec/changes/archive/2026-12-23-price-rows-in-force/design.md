# Design: Price row in force

## Decisions

- The rule lives on `PriceItem`, so every caller reads the dates the same way.
- The time is read when a quote selects a row, not when the page is fetched. A page cached for 24
  hours can hold both the current and the next price, and the quote moves to the next one on time.
- An end date that cannot be read counts as ended, as before. A start date that cannot be read
  counts as started, because the selectors ignored start dates before.
- A start date in the future must exclude the row. Without that check, the current and the next
  row would both match and the quote would fail as ambiguous.
