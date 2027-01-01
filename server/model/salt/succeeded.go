package model

// Succeeded is an SQL condition on a table of returns that tells whether one is a success, whatever
// the type of the column. Salt keeps the flag of runners and wheel functions only inside of their
// return, so that its own returner stores "false" for all of them. The runner salt.cmd runs commands
// on the master, and is a success for Salt even if the command fails. A job with several functions,
// whose names are stored like {state.apply,test.ping}, has a flag and a return code for each, which
// returners store as "false". It is a success if all of them are. salt-ssh stores no flag and no return
// code of its own: the return holds those of the device. Some functions have no return code there if
// they worked. Only these kinds are looked into.
const Succeeded = `(CASE WHEN fun = 'runner.salt.cmd' AND POSITION($nul$\u0000$nul$ IN "return"::text) = 0
	THEN COALESCE(lower(success::text) = 'true' OR "return"::jsonb ->> 'success' = 'true', false)
		AND COALESCE("return"::jsonb #>> '{return,retcode}', '') IN ('', '0')
	WHEN lower(success::text) = 'true' THEN true
	WHEN (fun LIKE 'runner.%' OR fun LIKE 'wheel.%') AND POSITION($nul$\u0000$nul$ IN "return"::text) = 0
	THEN COALESCE("return"::jsonb ->> 'success' = 'true', false)
	WHEN fun LIKE '{%' AND POSITION($nul$\u0000$nul$ IN full_ret::text) = 0
	THEN COALESCE(full_ret::jsonb @@ '$.retcode.**{1} == 0'
		AND NOT full_ret::jsonb @@ '$.retcode.**{1} != 0'
		AND NOT full_ret::jsonb @@ '$.success.**{1} != true', false)
	WHEN POSITION($nul$\u0000$nul$ IN full_ret::text) = 0
	THEN COALESCE(full_ret::jsonb -> 'retcode' IS NULL AND full_ret::jsonb -> 'success' IS NULL
		AND full_ret::jsonb #> '{return,_error}' IS NULL
		AND COALESCE(full_ret::jsonb #> '{return,return}', full_ret::jsonb #> '{return,retcode}') IS NOT NULL
		AND COALESCE(full_ret::jsonb #>> '{return,retcode}', '0') = '0', false)
	ELSE false END)`

// Failed is the opposite of Succeeded. It first leaves out the rows that need no look inside.
const Failed = "((success = 'false' OR fun = 'runner.salt.cmd') AND NOT " + Succeeded + ")"

// SuccessColumn selects Succeeded in place of the column success.
const SuccessColumn = Succeeded + "::text AS success"
