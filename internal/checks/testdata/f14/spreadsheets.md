- **Explain recurring updates:** when a less common formula clearly improves the workbook, add a short note next to its control or in the existing guide: why it helps, what the user can change, how to extend it. For example: "Add the next month as a new tab with the same layout and list its name in Setup; the summary formulas follow the same pattern." Keep it brief; do not comment every formula or open a new instruction tab for one note.

### Missing inputs, errors and overrides

- Do not invent source data or swap in another metric. If data is missing, leave the result unavailable and say which input is missing, next to the data and in the reply. For a rate keep the requested numerator, denominator, population and period.
- Tell a true zero from missing data, an unavailable result and a case that does not apply. Use `"n.a."`, a deliberate blank or a visible error, depending on what the calculation means. Right-align `n.a.` among numbers and never turn it into a zero for looks.
- `IFERROR` fits a deliberate, understood fallback and should not hide surprises. Test the expected condition directly, or use `IFNA` when only a missing match is expected. Do not wrap whole formulas in `IFERROR(...,0)` to make broken references vanish.
- A guard such as `ISNUMBER` must not turn a failed prerequisite into a healthy zero. Keep unexpected failures visible in the results they affect.
- Validate in the input or build step that owns the data, and only for the outputs that depend on it. A SUMIFS of zero does not prove records exist.
- A matched lookup key does not prove its value is filled in. Check required values before a lookup can turn a blank into zero, and keep a permitted zero.
- Add manual overrides only when the task, the template or the existing workflow needs them. Otherwise calculate from the drivers, and do not add an optional override row to every result.
- Keep deliberate zero overrides, blanks and rounding. A blank override may mean "use the base" and a zero override "use zero": these are different.

### Circular references and iterative calculation

Avoid circular references by accident. Use them on purpose only when the requested model needs it and the tool supports it. Document the loop, set and keep the iteration limits, and check convergence after changing inputs and after save and reopen. Do not silently enable iteration, change application-wide settings, or accept cached values or an error-free scan as proof. If the settings or the calculation cannot be verified, say so and use a verified or non-circular approach. Keep the audit sheet outside the loop.

A template that stores a chosen case with a self-retaining `IF` is a snapshot, not a live recalculation of every case; no assumption or business calculation may depend on it. Define how it is initialised and refreshed, show which case is captured, warn when it is stale, and verify capture in the intended engine. Do not use this pattern as the default way to compare scenarios.

Show case results as a compact comparison, with each case named above rows of comparable metrics and columns of periods. Keep refresh instructions secondary and label saved snapshots clearly.
