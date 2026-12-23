package model

// Succeeded is an SQL condition on a table of returns that tells whether one is a success, whatever
// the type of the column. Salt keeps the flag of runners and wheel functions only inside of their
// return, so that its own returner stores "false" for all of them. Only those are looked into.
const Succeeded = `(CASE WHEN lower(success::text) = 'true' THEN true
	WHEN (fun LIKE 'runner.%' OR fun LIKE 'wheel.%') AND POSITION($nul$\u0000$nul$ IN "return"::text) = 0
	THEN COALESCE("return"::jsonb ->> 'success' = 'true', false)
	ELSE false END)`

// SuccessColumn selects Succeeded in place of the column success.
const SuccessColumn = Succeeded + "::text AS success"
