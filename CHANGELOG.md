# Changelog

## [0.69.0](https://github.com/PaulChristophel/agartha/compare/v0.68.0...v0.69.0) (2027-01-01)


### Features

* let superusers create job tokens for service accounts ([ff11b73](https://github.com/PaulChristophel/agartha/commit/ff11b73f281bc6f3f5d85633ca18c29829f08aed))
* let superusers create job tokens for service accounts ([547ba2c](https://github.com/PaulChristophel/agartha/commit/547ba2ce32ec773891a8582836b6b9afb368fa63))

## [0.68.0](https://github.com/PaulChristophel/agartha/compare/v0.67.0...v0.68.0) (2026-12-31)


### Features

* API tokens for service accounts, limited to chosen actions ([4dc533f](https://github.com/PaulChristophel/agartha/commit/4dc533f7dc4a1b127e184270a4f8c2048470a667))
* API tokens for service accounts, limited to chosen actions ([02dd98f](https://github.com/PaulChristophel/agartha/commit/02dd98f7ea2a61c95107d303a50b832cdd0d8e80))


### Bug Fixes

* keep watching runs after a failed read, without rereading their output ([83f7973](https://github.com/PaulChristophel/agartha/commit/83f79732328805dfa3f9c3ad6dbb05eab518b301))
* keep watching runs after a failed read, without rereading their output ([b116f17](https://github.com/PaulChristophel/agartha/commit/b116f178efdaa87a1419f5884fb278f9e7833e01))

## [0.67.0](https://github.com/PaulChristophel/agartha/compare/v0.66.0...v0.67.0) (2026-12-31)


### Features

* add two-factor sign-in for local and LDAP accounts ([9e535dc](https://github.com/PaulChristophel/agartha/commit/9e535dce7bd952f5dbae8caae7c840fee009e847))
* add two-factor sign-in for local and LDAP accounts ([ae368f9](https://github.com/PaulChristophel/agartha/commit/ae368f9cd08bcacc1d9ad816061073284a66f82e))
* change credentials.key without losing second factors ([4779fe3](https://github.com/PaulChristophel/agartha/commit/4779fe3be7b49a7d0da9ea1c8e5376a414e2fce4))
* change credentials.key without losing stored credentials ([6ce1bf7](https://github.com/PaulChristophel/agartha/commit/6ce1bf7d314f84f1094ee5ea1551c6234d390219))
* change credentials.key without losing stored credentials ([885cb24](https://github.com/PaulChristophel/agartha/commit/885cb24dcdd6a9681b060ca9d0ea71e41f5cacd5))
* delete old audit entries after cleanup.audit_days ([41fe175](https://github.com/PaulChristophel/agartha/commit/41fe1758bdfd31c88b2ff47a078292352aec59e6))
* delete old audit entries after cleanup.audit_days ([ef93865](https://github.com/PaulChristophel/agartha/commit/ef93865f36a838ec568ddced8b7f0c8a6cc724a8))
* limit the database connections of each server ([d46187b](https://github.com/PaulChristophel/agartha/commit/d46187bd1f98e6a789af062a9e00334031e12a59))
* limit the database connections of each server ([a9bbdf3](https://github.com/PaulChristophel/agartha/commit/a9bbdf314d89b1a3722131b71898ca8de2d8200e))
* scan for vulnerabilities, sign images and add upgrade notes ([abc7bab](https://github.com/PaulChristophel/agartha/commit/abc7babef1002e86dec9ce50810fc1013f6f32c4))
* sign the released images and attach SBOMs ([ad43ca8](https://github.com/PaulChristophel/agartha/commit/ad43ca83ba2698ba9c0c56a32066c2a2d2b2855e))


### Bug Fixes

* apply salt.insecure to all connections to salt-api ([7f55726](https://github.com/PaulChristophel/agartha/commit/7f557263e83b80224ab31ba26cd25ba6b6ccfa3b))
* keep passwords, tokens and command arguments out of the server log ([523fca6](https://github.com/PaulChristophel/agartha/commit/523fca6f131d27cba2f9fc8985b7d96f96ab8668))
* keep secrets out of the server log and apply salt.insecure everywhere ([82ed15a](https://github.com/PaulChristophel/agartha/commit/82ed15a43a269aa3a8944c982a214eb2e1f818e4))
* stop reading from the database when the client is gone ([43873e0](https://github.com/PaulChristophel/agartha/commit/43873e0e4348aaf27a9d0d3e04b9c59fcc32aaee))

## [0.66.0](https://github.com/PaulChristophel/agartha/compare/v0.65.1...v0.66.0) (2026-12-31)


### Features

* add a setting that ignores harmless functions for reading ([215c2b1](https://github.com/PaulChristophel/agartha/commit/215c2b151468db8e03517abea524fc9cd34cfcc1))
* add a setting that ignores harmless functions for reading ([0959d93](https://github.com/PaulChristophel/agartha/commit/0959d93c0be19069017d43bd6eec60be4b30bad4))
* add a setting that restricts who can read pillar ([ad4f900](https://github.com/PaulChristophel/agartha/commit/ad4f90045cc409076d0c19ae03f6ad1616ac7e75))
* add a setting that restricts who can read pillar ([2fccf95](https://github.com/PaulChristophel/agartha/commit/2fccf95f9f4dd384b515448de1fe86fec1201ea2))
* let rollout steps need the approval of someone else ([bd39e14](https://github.com/PaulChristophel/agartha/commit/bd39e14b31599cb845e3679fbbdfa6f3e812f752))
* let rollout steps need the approval of someone else ([1216244](https://github.com/PaulChristophel/agartha/commit/12162449abf5f8f0a0eec97c987f2000b109d5bc))
* limit how many runs of a job and playbooks on a runner go on at once ([499b9c3](https://github.com/PaulChristophel/agartha/commit/499b9c3014646d6e7b7d956e53b44b500a6d83a6))
* match the API of Salt's cache to Salt's cache permissions ([963d459](https://github.com/PaulChristophel/agartha/commit/963d4591daf8db891b8dd0e691698d333f16940f))
* match the API of Salt's cache to Salt's cache permissions ([2a1db45](https://github.com/PaulChristophel/agartha/commit/2a1db457d79d8566f71ee0382a26d09ed0baf8ac))
* notify about manual and API runs, and limit concurrent runs ([2d38b49](https://github.com/PaulChristophel/agartha/commit/2d38b49bcc3e7a986244bfcf67b600b77ab2fdab))
* notify about runs started by hand or with an API token ([a8c7854](https://github.com/PaulChristophel/agartha/commit/a8c785449129e5fa9a50ba0b0a395e2fa469f991))


### Bug Fixes

* **deps:** nightly dependency update ([4ecfc0a](https://github.com/PaulChristophel/agartha/commit/4ecfc0a771bb482cb5e4a69d7c9c4ce3573362fa))

## [0.65.1](https://github.com/PaulChristophel/agartha/compare/v0.65.0...v0.65.1) (2026-12-31)


### Bug Fixes

* read teams through pg_pool in the Salt module ([660fbf6](https://github.com/PaulChristophel/agartha/commit/660fbf64ba615e47c3ee8cfa15571d8dc6e304c9))
* read teams through pg_pool in the Salt module ([227bf8e](https://github.com/PaulChristophel/agartha/commit/227bf8e7fd8a75be181560e0b7dc4e43dea4869f))
* support psycopg 3 and pg_pool in all Salt modules ([361a76f](https://github.com/PaulChristophel/agartha/commit/361a76f3f162c1d2489b9dc86bbd037d3fc36298))
* support psycopg 3 and pg_pool in all Salt modules ([4166e6b](https://github.com/PaulChristophel/agartha/commit/4166e6bedaa52b72113d5ed470ebd28cae49a396))

## [0.65.0](https://github.com/PaulChristophel/agartha/compare/v0.64.10...v0.65.0) (2026-12-31)


### Features

* add teams from Salt groups and show Salt permissions ([3b7b400](https://github.com/PaulChristophel/agartha/commit/3b7b400902edc9f13a92b4fa8e722af8021c4a8a))
* let teams have permissions in Salt ([691ecd9](https://github.com/PaulChristophel/agartha/commit/691ecd93af10d37290e934ffe06dee594223962c))
* let teams have permissions in Salt ([0edc112](https://github.com/PaulChristophel/agartha/commit/0edc1126be1a8299547edc7c55f541a45994ed34))


### Bug Fixes

* stop returning the sign-in token hash with user settings ([83fa5aa](https://github.com/PaulChristophel/agartha/commit/83fa5aa28d79f4dd5d770a4cdcde729bbb29748d))
* stop returning the sign-in token hash with user settings ([70f78f6](https://github.com/PaulChristophel/agartha/commit/70f78f68470a409abee6572d41374fd96d01b19f))

## [0.64.10](https://github.com/PaulChristophel/agartha/compare/v0.64.9...v0.64.10) (2026-12-30)


### Bug Fixes

* **deps:** nightly dependency update ([0f6fa00](https://github.com/PaulChristophel/agartha/commit/0f6fa00b1f3395cba155690c9d272627ae3accfa))

## [0.64.9](https://github.com/PaulChristophel/agartha/compare/v0.64.8...v0.64.9) (2026-12-29)


### Bug Fixes

* **deps:** nightly dependency update ([dec038f](https://github.com/PaulChristophel/agartha/commit/dec038fe3802529961327e4273d8cee543f943e2))

## [0.64.8](https://github.com/PaulChristophel/agartha/compare/v0.64.7...v0.64.8) (2026-12-28)


### Bug Fixes

* **deps:** nightly dependency update ([1067fdd](https://github.com/PaulChristophel/agartha/commit/1067fdd9e29b36bbd389760d45205e4464dbcb31))

## [0.64.7](https://github.com/PaulChristophel/agartha/compare/v0.64.6...v0.64.7) (2026-12-27)


### Bug Fixes

* **deps:** nightly dependency update ([342aa90](https://github.com/PaulChristophel/agartha/commit/342aa903cac0552e02ea9e5d151b0b2faaaea179))

## [0.64.6](https://github.com/PaulChristophel/agartha/compare/v0.64.5...v0.64.6) (2026-12-26)


### Bug Fixes

* **deps:** nightly dependency update ([121b3f1](https://github.com/PaulChristophel/agartha/commit/121b3f15ed0bb2d154789cd0214fcec1c30805c2))

## [0.64.5](https://github.com/PaulChristophel/agartha/compare/v0.64.4...v0.64.5) (2026-12-25)


### Bug Fixes

* **deps:** nightly dependency update ([166a196](https://github.com/PaulChristophel/agartha/commit/166a196c1024fd9ac1840b97f3a08f47d872816e))

## [0.64.4](https://github.com/PaulChristophel/agartha/compare/v0.64.3...v0.64.4) (2026-12-24)


### Bug Fixes

* **deps:** nightly dependency update ([7bf2346](https://github.com/PaulChristophel/agartha/commit/7bf2346e2d8f09a92c14fb2fd50da1b1f03a3b5e))

## [0.64.3](https://github.com/PaulChristophel/agartha/compare/v0.64.2...v0.64.3) (2026-12-24)


### Bug Fixes

* use the Python of Salt where the one of the system is too old for Ansible ([d8d44e6](https://github.com/PaulChristophel/agartha/commit/d8d44e619f80a4ef3f8d0d8835146948a1cc1e05))
* use the Python of Salt where the one of the system is too old for Ansible ([0a494da](https://github.com/PaulChristophel/agartha/commit/0a494da213aa976a2c61119e908bb1b8f574021b))

## [0.64.2](https://github.com/PaulChristophel/agartha/compare/v0.64.1...v0.64.2) (2026-12-24)


### Bug Fixes

* don't show jobs with several functions as failed ([4e6b0df](https://github.com/PaulChristophel/agartha/commit/4e6b0df4b8ffa3b689f60009db72803e0d7f675d))
* don't show jobs with several functions as failed ([cd1d5ab](https://github.com/PaulChristophel/agartha/commit/cd1d5ab7105b39079d50b49d7f57a2c1fc94ad40))
* show which minions a job retry covers, and ask first ([ab18501](https://github.com/PaulChristophel/agartha/commit/ab185011dc9f9dd5c4476e2f5458f91a03ecd635))
* show which minions a job retry covers, and ask first ([03977b4](https://github.com/PaulChristophel/agartha/commit/03977b4eb940521658775008c7703dbaddf8b961))

## [0.64.1](https://github.com/PaulChristophel/agartha/compare/v0.64.0...v0.64.1) (2026-12-24)


### Bug Fixes

* keep trying when a database timeout stops the migration ([759b171](https://github.com/PaulChristophel/agartha/commit/759b17143b4edf5ee04799b567222443d726c295))
* keep trying when a database timeout stops the migration ([4d98837](https://github.com/PaulChristophel/agartha/commit/4d9883749d051e80595e6895c5f0fea24fc7b1f5))

## [0.64.0](https://github.com/PaulChristophel/agartha/compare/v0.63.0...v0.64.0) (2026-12-23)


### Features

* keep pillar from API tokens unless allowed ([a615b96](https://github.com/PaulChristophel/agartha/commit/a615b96f1ee60886790a7c185c2e393a5a668d06))
* keep pillar from API tokens unless allowed ([bcd63ed](https://github.com/PaulChristophel/agartha/commit/bcd63ed9a7883e06ca0e525136e6c9a42fcba72d))
* list all minions where a state fails ([17ffb25](https://github.com/PaulChristophel/agartha/commit/17ffb253a31064a049830e5974d4146813825a12))
* list all minions where a state fails ([8416212](https://github.com/PaulChristophel/agartha/commit/8416212288b11016baec8b6a1fc784de96857f78))
* run a single failed state again ([e207004](https://github.com/PaulChristophel/agartha/commit/e207004b5f825e4bc99468b1d98bb7f92d36d8b2))
* run a single failed state again ([dbc8ac3](https://github.com/PaulChristophel/agartha/commit/dbc8ac3af0bd5818558162b9c2e4139632f76cfe))

## [0.63.0](https://github.com/PaulChristophel/agartha/compare/v0.62.0...v0.63.0) (2026-12-23)


### Features

* alert when functions fail far more often than usual ([9281931](https://github.com/PaulChristophel/agartha/commit/928193186ccea9d10f509ffd05218a670068e0a5))
* alert when functions fail far more often than usual ([a9f0328](https://github.com/PaulChristophel/agartha/commit/a9f03283bccd13c457facadb19601e650463c564))
* API tokens that only read, or only run chosen jobs ([56eb42c](https://github.com/PaulChristophel/agartha/commit/56eb42cb513e79a611f860b173f34ef265a4d338))
* API tokens that only read, or only run chosen jobs ([dcf7073](https://github.com/PaulChristophel/agartha/commit/dcf7073a70da57bf8a0f705bee3a200201d12d72))
* delete many minions at once ([cd12239](https://github.com/PaulChristophel/agartha/commit/cd122392d89148e8794f16c4d5a6c333c57eb043))
* delete many minions at once ([13a45c1](https://github.com/PaulChristophel/agartha/commit/13a45c15c1f5391f3c642c39f04ea86fab05e7b9))
* follow events and runs live ([ed8a2e2](https://github.com/PaulChristophel/agartha/commit/ed8a2e22aaa66fa2e2daad259a9be22cbf67af0f))
* follow events and runs live ([0eb4a5c](https://github.com/PaulChristophel/agartha/commit/0eb4a5c373662208f415822004ad44e40365f08c))
* list open problems ([ccfe33d](https://github.com/PaulChristophel/agartha/commit/ccfe33d6652f132d606439c2998e4569db2039f9))
* list open problems ([2742c2b](https://github.com/PaulChristophel/agartha/commit/2742c2b390ae75eeee7629770139855f7082cacf))
* metrics for Prometheus ([ecf1454](https://github.com/PaulChristophel/agartha/commit/ecf1454e5dfee83196dd66d823dd7af7c1173b31))
* metrics for Prometheus ([9096fee](https://github.com/PaulChristophel/agartha/commit/9096fee4456d7e444d82abf75a9775adad7432d9))
* open the returns behind the Functions chart ([8f7011a](https://github.com/PaulChristophel/agartha/commit/8f7011a441899604f9c043da61dfee78a8e2ee3b))
* open the returns behind the Functions chart ([aa1cbb2](https://github.com/PaulChristophel/agartha/commit/aa1cbb2ca6518109b86b138a8166b02d5eec16e3))
* read a single saved job, schedule or team ([bc1ce37](https://github.com/PaulChristophel/agartha/commit/bc1ce37061a02d7de26a22fcbc34345157592ed0))
* read a single saved job, schedule or team ([7d1d426](https://github.com/PaulChristophel/agartha/commit/7d1d4269492a049e068d9e9d3b8bfc829989f5c2))
* repeat a request for a run without starting it twice ([0195892](https://github.com/PaulChristophel/agartha/commit/019589210d55749d9388e220ab3439565ddd446a))
* repeat a request for a run without starting it twice ([86dc418](https://github.com/PaulChristophel/agartha/commit/86dc4188085edf093b667df6118576ba28dd944c))
* show the most common failing states ([f3c9eef](https://github.com/PaulChristophel/agartha/commit/f3c9eef6b63d57c7d552868487fcc78f8626b036))
* show the most common failing states ([91fc5bb](https://github.com/PaulChristophel/agartha/commit/91fc5bb71cf2e64d8dc0ec2778104358c9ca27b8))
* wait for the end of a run in one request ([28ed514](https://github.com/PaulChristophel/agartha/commit/28ed5149e625a501a0f36e97ad4130f95afdb9f0))
* wait for the end of a run in one request ([4fba3c7](https://github.com/PaulChristophel/agartha/commit/4fba3c7bdb9055f7f13f65b4808f517173b532b1))
* watch events as they arrive ([82e8bc6](https://github.com/PaulChristophel/agartha/commit/82e8bc68adae38ef8f23928d3429c7ca5ddc71cf))
* watch events as they arrive ([9095a20](https://github.com/PaulChristophel/agartha/commit/9095a209f8104f951839455a14c1a94ec91e7d2a))


### Bug Fixes

* keep long lists of minions out of the address of the Run page ([8d7d37f](https://github.com/PaulChristophel/agartha/commit/8d7d37f5ec1e3c95575d18e392df4c086f551550))
* keep long lists of minions out of the address of the Run page ([fdb9529](https://github.com/PaulChristophel/agartha/commit/fdb95294f28a44a47811d1076b968b86df3e41fe))
* show runs of salt.cmd with a failed command as failed ([ffadaf3](https://github.com/PaulChristophel/agartha/commit/ffadaf353f4d4699fafcafdd2f89ee3783383c70))
* show runs of salt.cmd with a failed command as failed ([08dc1fe](https://github.com/PaulChristophel/agartha/commit/08dc1fef29889ab297e96156f9830467502f418f))

## [0.62.0](https://github.com/PaulChristophel/agartha/compare/v0.61.1...v0.62.0) (2026-12-23)


### Features

* add a search box to every page ([7c3a8f8](https://github.com/PaulChristophel/agartha/commit/7c3a8f807a061d80a369fb13384bb60f4c49c1c7))
* add a search box to every page ([b789d43](https://github.com/PaulChristophel/agartha/commit/b789d430d887f2923963eb9c83dda80aeabbccd8))
* add quick time ranges to the lists ([1e41515](https://github.com/PaulChristophel/agartha/commit/1e41515c6ccbecd3e5df87a46b1f136c2df8aae4))
* add quick time ranges to the lists ([2384d00](https://github.com/PaulChristophel/agartha/commit/2384d00aca4dbf9646fca771329cacf02163da32))
* alert about problems with minions ([5a4e046](https://github.com/PaulChristophel/agartha/commit/5a4e0464b07356b241a0f8ee8de5839c5f6e1a30))
* alert about problems with minions ([3e0e98b](https://github.com/PaulChristophel/agartha/commit/3e0e98bc17e9849bfc130041b2deffb390d1ce06))
* ask before running on many minions ([3d3edba](https://github.com/PaulChristophel/agartha/commit/3d3edba1ae1a50ce8f3347e892221bb43ca81d23))
* ask before running on many minions ([d1c665d](https://github.com/PaulChristophel/agartha/commit/d1c665d0078594c683e7800b9f2631915bdd4b0c))
* calculate key fingerprints from the database ([fc2693d](https://github.com/PaulChristophel/agartha/commit/fc2693d8b655d4b86f2262087691154419465e2b))
* compare two minions ([3ee6388](https://github.com/PaulChristophel/agartha/commit/3ee63881defe4a7d044378b957e59ba0cc38a9ce))
* compare two minions ([bb24163](https://github.com/PaulChristophel/agartha/commit/bb24163957f1801a4a1a190dea495ddeb6f740c1))
* delete old jobs and events if asked to ([d78273a](https://github.com/PaulChristophel/agartha/commit/d78273a3193641cc935c360db8149011a4adf479))
* delete old jobs and events if asked to ([89fc109](https://github.com/PaulChristophel/agartha/commit/89fc109ff252bb5ecc24e9282191e0b85d5d1aad))
* export jobs and returns to CSV ([8a49210](https://github.com/PaulChristophel/agartha/commit/8a49210a91f7c6e5f8df9e578e054ecece6a3d23))
* export jobs and returns to CSV ([cb6a237](https://github.com/PaulChristophel/agartha/commit/cb6a2376d9074d6d347f46a19044c9107beb95e3))
* filter jobs, returns and events by function and arguments ([987a705](https://github.com/PaulChristophel/agartha/commit/987a7059f2a8236f9f75a6abdbfc1e73e0d5f095))
* filter jobs, returns and events by function and arguments ([aa68e5d](https://github.com/PaulChristophel/agartha/commit/aa68e5dc0a5b50c624fde8c8b8b70066aae607b6))
* group the menu ([cdf7a81](https://github.com/PaulChristophel/agartha/commit/cdf7a81b0a2675dbdb45e060d0214bd180db13d8))
* group the menu ([d7f2fee](https://github.com/PaulChristophel/agartha/commit/d7f2fee85ae6ab51676fc9dbbdd3f466c06261ae))
* link the dashboard counts to the pages behind them ([a816e8d](https://github.com/PaulChristophel/agartha/commit/a816e8de1cd2bec87daa666fd66a9720e1cd1d53))
* link the dashboard counts to the pages behind them ([b4be76c](https://github.com/PaulChristophel/agartha/commit/b4be76cbf53ae8349babc755c96b365ceaeca933))
* make the minion details page easier to use ([d890461](https://github.com/PaulChristophel/agartha/commit/d890461599ead77598fd79f243f51eb7df19b063))
* make the minion details page easier to use ([ec3a467](https://github.com/PaulChristophel/agartha/commit/ec3a4673b75531f12f5ed55bcd231235fe4e1ca2))
* offer recent commands on the Run page ([5b0eb06](https://github.com/PaulChristophel/agartha/commit/5b0eb06fbcaa78f851d55d44d032de3b8bb24db8))
* offer recent commands on the Run page ([d052ce0](https://github.com/PaulChristophel/agartha/commit/d052ce0873249736a103b2692297fb517e21e053))
* refresh the lists by hand or every 10 seconds ([f0b667a](https://github.com/PaulChristophel/agartha/commit/f0b667a32801dedccb5bcd3e745a559a1c361e53))
* refresh the lists by hand or every 10 seconds ([54a421b](https://github.com/PaulChristophel/agartha/commit/54a421bb60a3cd55f2191f5f9a0f6f91ae6a0f65))
* save filters and share them with teams ([261d0d2](https://github.com/PaulChristophel/agartha/commit/261d0d270baeb7aaf78bdcc4aea7b44d9981a87d))
* save filters and share them with teams ([f80d115](https://github.com/PaulChristophel/agartha/commit/f80d115f12560014dfad89e3524ab250def1b64a))
* search, copy, download and shorten outputs ([eff761b](https://github.com/PaulChristophel/agartha/commit/eff761b815d20d7aaf395cfaa7b2aa29526da870))
* search, copy, download and shorten outputs ([bd3b7ad](https://github.com/PaulChristophel/agartha/commit/bd3b7ad36414541e04aee2862ec0aaae629a6766))
* select all minions that match the filters ([0bf902d](https://github.com/PaulChristophel/agartha/commit/0bf902da75608feddedf75db64055ba89d880618))
* select all minions that match the filters ([fb22af4](https://github.com/PaulChristophel/agartha/commit/fb22af4d4db82281c588dc9e012494f10df3e7f5))
* show arguments in the job and return lists ([01c7907](https://github.com/PaulChristophel/agartha/commit/01c790777df717d8fce0c4031b231f102afa3040))
* show arguments in the job and return lists ([92c7dca](https://github.com/PaulChristophel/agartha/commit/92c7dca8675a21437a9dd0795e39ce01fc75a213))
* show conformity over time ([01995f2](https://github.com/PaulChristophel/agartha/commit/01995f2d59c969f70e2351e519819a719eed5a2d))
* show conformity over time ([eacaebe](https://github.com/PaulChristophel/agartha/commit/eacaebec238f9391de11aff0a0e34cfece9fbcca))
* show how often functions run and fail over time ([be2aeb7](https://github.com/PaulChristophel/agartha/commit/be2aeb723055ed75494d715fde9bea09f88688a8))
* show how often functions run and fail over time ([cde60ac](https://github.com/PaulChristophel/agartha/commit/cde60acbaaaa24763155734db1d82401b2035375))
* show the fingerprints of keys and link to their minions ([f13f14c](https://github.com/PaulChristophel/agartha/commit/f13f14c4b79227fd968d69f2da529b375ca7791b))
* show the fingerprints of keys and link to their minions ([52c8ce3](https://github.com/PaulChristophel/agartha/commit/52c8ce34917da0527cf8c581c80be6eb812695d0))
* show the results of jobs in the job list ([1fbc5cd](https://github.com/PaulChristophel/agartha/commit/1fbc5cd191cc4524d17ca44583ef248af00d1a90))
* show the results of jobs in the job list ([ffed1a0](https://github.com/PaulChristophel/agartha/commit/ffed1a0adcce70a4b85eed1fa79b2b564780512f))
* test states first on the Run page ([82a1840](https://github.com/PaulChristophel/agartha/commit/82a18407bb507b75d7902eba3491148817ac78f7))
* test states first on the Run page ([3b7fa73](https://github.com/PaulChristophel/agartha/commit/3b7fa73cebdb9ed5ac0dc2b225f3102a98073737))


### Bug Fixes

* complete all minions on the command line and keep small pages small ([1185d50](https://github.com/PaulChristophel/agartha/commit/1185d50b4c612f2ed053b9b6ded80e59a4a0bbe6))
* complete all minions on the command line and keep small pages small ([2392a55](https://github.com/PaulChristophel/agartha/commit/2392a55a49ef146bf5842559e001692d3a45c40e))
* filter returns by functions that ran in one command ([7f44816](https://github.com/PaulChristophel/agartha/commit/7f448166c1ccbd60bf4920aa7320dc3ffdefb479))
* filter returns by functions that ran in one command ([1dffd39](https://github.com/PaulChristophel/agartha/commit/1dffd3967deaf5e79f56456a6249fa37708bedc6))
* run commands with several functions again ([925ed1d](https://github.com/PaulChristophel/agartha/commit/925ed1da102b78ece8c87952495d3484f5f5e407))
* run commands with several functions again ([8ffa375](https://github.com/PaulChristophel/agartha/commit/8ffa3751c360777141497ca8bb6331c3a9204ffd))
* search all functions when suggesting them ([6a29d83](https://github.com/PaulChristophel/agartha/commit/6a29d833ba4cf0ec7523801d646f9c5c3ded1102))
* search all functions when suggesting them ([9a82a50](https://github.com/PaulChristophel/agartha/commit/9a82a509c61f3e7a951badd7d0fd69a97d1ba801))
* show only one minion's returns when its page links to them ([3db4d77](https://github.com/PaulChristophel/agartha/commit/3db4d77f7125a15af0390a5236473d6be18f8cac))
* show only one minion's returns when its page links to them ([a9bba32](https://github.com/PaulChristophel/agartha/commit/a9bba32448b325513269740ba38cb8649ef66acb))
* show the real result of runners and wheel functions ([986abd5](https://github.com/PaulChristophel/agartha/commit/986abd5a4c895f217e2f442e24a1864a094e35ff))
* show the real result of runners and wheel functions ([9445370](https://github.com/PaulChristophel/agartha/commit/944537070058b41d97d86cc298fc251991de3bbc))

## [0.61.1](https://github.com/PaulChristophel/agartha/compare/v0.61.0...v0.61.1) (2026-12-23)


### Bug Fixes

* **deps:** nightly dependency update ([9b95aac](https://github.com/PaulChristophel/agartha/commit/9b95aac3eb0fe33716444f25eb790e02c21b83ce))

## [0.61.0](https://github.com/PaulChristophel/agartha/compare/v0.60.0...v0.61.0) (2026-12-23)


### Features

* check what a runner has and lacks ([4e34c0f](https://github.com/PaulChristophel/agartha/commit/4e34c0f1b24dd7dea6e8513ed68b5f7cd4176a1f))
* check what a runner has and lacks ([69787da](https://github.com/PaulChristophel/agartha/commit/69787da1927ee87cff44a76f54e3216aba668290))
* install Ansible content and packages from own mirrors ([75c2886](https://github.com/PaulChristophel/agartha/commit/75c288691fb8b3d882e9a0c34303966ded24d74d))
* install Ansible content and packages from own mirrors ([646c7a4](https://github.com/PaulChristophel/agartha/commit/646c7a489f675e9d0bbc65e3e5229076dee5d50e))

## [0.60.0](https://github.com/PaulChristophel/agartha/compare/v0.59.1...v0.60.0) (2026-12-23)


### Features

* make the conformity page easier to use ([9739b1b](https://github.com/PaulChristophel/agartha/commit/9739b1b848cf936a25aaeff5546bf1942fb54826))
* make the conformity page easier to use ([21246ab](https://github.com/PaulChristophel/agartha/commit/21246ab348d4d9a7863d40085cd953ce70b09927))
* show older runs and search schedules, teams and credentials ([c1c3633](https://github.com/PaulChristophel/agartha/commit/c1c363331d713165e1355eab74f40dc09ef8e78f))
* show older runs and search schedules, teams and credentials ([d798a74](https://github.com/PaulChristophel/agartha/commit/d798a747ddcc5b6e6dfcfc0c4fd281abb0cf05d6))
* summarize conformity and show how old its data is ([6de95c5](https://github.com/PaulChristophel/agartha/commit/6de95c5c4564cd654846d44f19c320bb503780f8))
* summarize conformity and show how old its data is ([201b63a](https://github.com/PaulChristophel/agartha/commit/201b63a82738ca30dde997709b4a8d1ecddaa39f))


### Bug Fixes

* confirm risky minion actions and show failures ([dbf85f8](https://github.com/PaulChristophel/agartha/commit/dbf85f8c5f30c6dfc92720ce33fa9051a8352143))
* confirm risky minion actions and show failures ([52dcbcf](https://github.com/PaulChristophel/agartha/commit/52dcbcfe9169d9a6f86e8b73be922f06e6a0a26d))
* give pages matching titles and lists a complete order ([18bd955](https://github.com/PaulChristophel/agartha/commit/18bd955876a1d6f0f892916baca0e7df039f4458))
* give pages matching titles and lists a complete order ([1a3f750](https://github.com/PaulChristophel/agartha/commit/1a3f750ee1f8c94582f314f1599b00b98dc485d8))
* load the output of a job's minions only when it is opened ([717da55](https://github.com/PaulChristophel/agartha/commit/717da55fe8df8dbf0afd2bb1ba7d5403a5547a22))
* load the output of a job's minions only when it is opened ([2b553de](https://github.com/PaulChristophel/agartha/commit/2b553defe955b9e47b2ec0b813216e1d2f2cafe0))
* make the conformity, return and event detail pages clearer ([d7b4609](https://github.com/PaulChristophel/agartha/commit/d7b4609f9845addb94f48e0a0740b38d557d764c))
* make the conformity, return and event detail pages clearer ([5c18b83](https://github.com/PaulChristophel/agartha/commit/5c18b83d9d5789aebf3a4847b656b031c9839332))
* make the job, return and event lists reliable to filter ([e2e0fb1](https://github.com/PaulChristophel/agartha/commit/e2e0fb16e710abe319ac867177530cb1755ef6a6))
* make the job, return and event lists reliable to filter ([0c1170b](https://github.com/PaulChristophel/agartha/commit/0c1170bb59d59d76d6daf15088a44de14213963a))
* make the minion list reliable to filter and export ([821ddff](https://github.com/PaulChristophel/agartha/commit/821ddff1d4bd772b184027a1ca41353db40f72a0))
* make the minion list reliable to filter and export ([d8cf859](https://github.com/PaulChristophel/agartha/commit/d8cf8594910561be70273b508258c3d7747b3524))
* return to the page that asked to sign in ([f2fbc80](https://github.com/PaulChristophel/agartha/commit/f2fbc80356c74e6193fb55241128c51c097f79a4))
* return to the page that asked to sign in ([0780020](https://github.com/PaulChristophel/agartha/commit/07800206ce7b0642601f7b13650680742ffb4309))
* show minions with broken or no highstates in conformity ([bd1c480](https://github.com/PaulChristophel/agartha/commit/bd1c480229edbb10b0e353266b17b4830542612b))
* show minions with broken or no highstates in conformity ([42005ed](https://github.com/PaulChristophel/agartha/commit/42005ed19a54a13a37e60445b64c445c31b67241))
* show the right minion details and stop hiding failures ([95d7131](https://github.com/PaulChristophel/agartha/commit/95d713160588d858ebf2f512a31dfe2466d16cb4))
* show the right minion details and stop hiding failures ([c7d2372](https://github.com/PaulChristophel/agartha/commit/c7d23729efe6b2505ca21372e78547ada99efab1))

## [0.59.1](https://github.com/PaulChristophel/agartha/compare/v0.59.0...v0.59.1) (2026-12-22)


### Bug Fixes

* keep Ansible facts from playbooks run from the Salt master ([3b3ce81](https://github.com/PaulChristophel/agartha/commit/3b3ce81d3603f58be2d570e7510d10deb24121a7))
* keep Ansible facts from playbooks run from the Salt master ([dcee13b](https://github.com/PaulChristophel/agartha/commit/dcee13b2e6954fa6f5ae14d970e3f25a60c9a07c))

## [0.59.0](https://github.com/PaulChristophel/agartha/compare/v0.58.0...v0.59.0) (2026-12-22)


### Features

* show the Ansible facts tab after grains and pillar, only with facts ([fa5c948](https://github.com/PaulChristophel/agartha/commit/fa5c94802acd33df5715acb9ce9b3220816476fa))
* show the Ansible facts tab after grains and pillar, only with facts ([4065064](https://github.com/PaulChristophel/agartha/commit/4065064e62f5af903d6b30557b677160cd419005))

## [0.58.0](https://github.com/PaulChristophel/agartha/compare/v0.57.0...v0.58.0) (2026-12-22)


### Features

* add dashboard cards for approvals, failures, schedules and quiet minions ([63d2415](https://github.com/PaulChristophel/agartha/commit/63d241576b7b0cfd6a76345f6fa4286a2a86cce9))
* add dashboard cards for devices in trouble and sync problems ([138fa9d](https://github.com/PaulChristophel/agartha/commit/138fa9d3080bfaead4d74fa76f0fa7c881f89c9f))
* add dashboard cards for recent activity and expiring tokens ([1e5a3c9](https://github.com/PaulChristophel/agartha/commit/1e5a3c91e8cf5396f6dfb1edd8e181ab158ddd72))
* dashboard cards and an arrangeable dashboard ([14f22b6](https://github.com/PaulChristophel/agartha/commit/14f22b62907c7e455ce330d6287508bef13a360b))
* let superusers change some settings on the administration page ([cb1e988](https://github.com/PaulChristophel/agartha/commit/cb1e98817a87b22305374a0a2375382d319955fa))
* let superusers change some settings on the administration page ([ebb9eb2](https://github.com/PaulChristophel/agartha/commit/ebb9eb2784bcc9abe222864106dd59c5081d3441))
* let users arrange the dashboard ([6d270b6](https://github.com/PaulChristophel/agartha/commit/6d270b69e38cd72ca348c246e1b4fc8bfff8241e))
* show Ansible facts on the minion detail page ([a8a427e](https://github.com/PaulChristophel/agartha/commit/a8a427e7de59f7a9a95b2c80fe6c1eb8d1b46cf3))
* show Ansible facts on the minion detail page ([cdc8220](https://github.com/PaulChristophel/agartha/commit/cdc822093132ec1176fa20c00d55f5e8bdc46192))

## [0.57.0](https://github.com/PaulChristophel/agartha/compare/v0.56.0...v0.57.0) (2026-12-22)


### Features

* read the versions that the Salt master records at startup ([526a114](https://github.com/PaulChristophel/agartha/commit/526a1141e3dceac5df0f5062dccb27842f89c34a))
* read the versions that the Salt master records at startup ([ff5a05e](https://github.com/PaulChristophel/agartha/commit/ff5a05e69707766e0e627119ffa94a834ac32124))

## [0.56.0](https://github.com/PaulChristophel/agartha/compare/v0.55.1...v0.56.0) (2026-12-22)


### Features

* show the Ansible version and keep the versions for an hour ([59685ad](https://github.com/PaulChristophel/agartha/commit/59685ad4e284a5e16cefabdb20fb31e5c0ac0ce1))
* show the Ansible version and keep the versions for an hour ([83c8bce](https://github.com/PaulChristophel/agartha/commit/83c8bce7c2402bdfddd5d26a20c7776dcd807adf))

## [0.55.1](https://github.com/PaulChristophel/agartha/compare/v0.55.0...v0.55.1) (2026-12-22)


### Bug Fixes

* stop the dashboard from showing "Missing auth token" ([36fecea](https://github.com/PaulChristophel/agartha/commit/36feceacb510d02af324b0d62a0961942e31ed05))
* stop the dashboard from showing "Missing auth token" ([5c951e3](https://github.com/PaulChristophel/agartha/commit/5c951e3dd9ee02c9827f4b0599d6a7697cf7d1fb))

## [0.55.0](https://github.com/PaulChristophel/agartha/compare/v0.54.0...v0.55.0) (2026-12-22)


### Features

* edit rollouts as a graph ([ab8dff0](https://github.com/PaulChristophel/agartha/commit/ab8dff0abee37a8f5acec4a78e8e62a0f185958b))
* edit rollouts as a graph ([2f668c7](https://github.com/PaulChristophel/agartha/commit/2f668c7540985073b444564272cc25d883addef0))

## [0.54.0](https://github.com/PaulChristophel/agartha/compare/v0.53.0...v0.54.0) (2026-12-22)


### Features

* add an administration page for superusers ([3f91939](https://github.com/PaulChristophel/agartha/commit/3f919396d7fa2885678a8e712bab1473d934842e))
* add custom credential types ([34b3266](https://github.com/PaulChristophel/agartha/commit/34b32666833a3887c05039c46485b7d9e20836e2))
* add smart device lists ([b18f6b0](https://github.com/PaulChristophel/agartha/commit/b18f6b026f53b5274624420ca2bbdfbff4ea1653))
* administration, smart lists, ad hoc commands, custom credential types and more ([48ede5e](https://github.com/PaulChristophel/agartha/commit/48ede5e0aa724035a7e9fbc3454ada3f24213dbc))
* forward the audit log and run results ([dfa920b](https://github.com/PaulChristophel/agartha/commit/dfa920b5d29fa785329fa711c4b3ccc35aae484d))
* keep host recaps and device facts from playbooks ([6c773cb](https://github.com/PaulChristophel/agartha/commit/6c773cba67f9cec584227157c2a4db1a25d02106))
* let approvals in rollouts time out ([9c4489b](https://github.com/PaulChristophel/agartha/commit/9c4489b2c73b47ae0b6e41a33cfbb890ac272a7c))
* read secrets from AWS Secrets Manager and Azure Key Vault ([2a92b1f](https://github.com/PaulChristophel/agartha/commit/2a92b1fe23fc4260356e104c13d6570906186b90))
* run ad hoc commands on device lists ([c9a256d](https://github.com/PaulChristophel/agartha/commit/c9a256dd36d0783c6284c69ddb89dfdafa7bf3c1))
* run playbooks from the master by default where allowed ([314449b](https://github.com/PaulChristophel/agartha/commit/314449be3923739409f7a42c259f2c6005a86f12))


### Bug Fixes

* keep double braces out of the API documentation ([f85bbda](https://github.com/PaulChristophel/agartha/commit/f85bbdae11c14d777b97de5809303ce80b40497c))
* satisfy the linters ([f95468e](https://github.com/PaulChristophel/agartha/commit/f95468ef2a67cd6de286ac70c1358b2435619744))

## [0.53.0](https://github.com/PaulChristophel/agartha/compare/v0.52.0...v0.53.0) (2026-12-22)


### Features

* compare runners with salt-ssh on the help page ([e8ff867](https://github.com/PaulChristophel/agartha/commit/e8ff867306c115505ef596f52f66b8cbc54be5e3))
* offer device lists to salt-ssh ([dea3fba](https://github.com/PaulChristophel/agartha/commit/dea3fba9cc7cbe0d65945a0551d9aa41778d6902))
* offer device lists to salt-ssh, and more help ([e738f30](https://github.com/PaulChristophel/agartha/commit/e738f30f0cc3e6629c65dd8ed15c57c637a2edcd))
* show examples of webhook jobs on the help page ([c35111c](https://github.com/PaulChristophel/agartha/commit/c35111c051b8cccfbfb3c2dd5eef1bd48db859e6))

## [0.52.0](https://github.com/PaulChristophel/agartha/compare/v0.51.0...v0.52.0) (2026-12-21)


### Features

* explain scheduling on the help page ([a43f978](https://github.com/PaulChristophel/agartha/commit/a43f97893b5aef087ef79c349b7419c33e6f6ec4))

## [0.51.0](https://github.com/PaulChristophel/agartha/compare/v0.50.0...v0.51.0) (2026-12-21)


### Features

* explain Agartha on a help page ([0aa4ffc](https://github.com/PaulChristophel/agartha/commit/0aa4ffc7b9f28aa239eea6acd0f036833cd3766a))
* explain Agartha on a help page ([bb727de](https://github.com/PaulChristophel/agartha/commit/bb727de2f36e441292c590b09ad503761bcad245))

## [0.50.0](https://github.com/PaulChristophel/agartha/compare/v0.49.1...v0.50.0) (2026-12-21)


### Features

* slow down guessing passwords at sign-in ([fe67746](https://github.com/PaulChristophel/agartha/commit/fe6774624d18dbd4f5a00c60819ed192b686d730))
* slow down guessing passwords at sign-in ([0e81919](https://github.com/PaulChristophel/agartha/commit/0e81919da4561c4c2bedb12cdeb5f927d517d6f4))


### Bug Fixes

* stop changing the api_tokens table at every start ([457722d](https://github.com/PaulChristophel/agartha/commit/457722d53f0faa4245166eceb7f1414308744f05))

## [0.49.1](https://github.com/PaulChristophel/agartha/compare/v0.49.0...v0.49.1) (2026-12-21)


### Bug Fixes

* accept 7 for Sunday in schedules and drop outdated syncs ([6cf41f4](https://github.com/PaulChristophel/agartha/commit/6cf41f411bce025ae7af7401bcb812785f45f055))
* copy and fetch files correctly in playbooks from the Salt master ([7831219](https://github.com/PaulChristophel/agartha/commit/7831219e0bb70fe851d2a5c7bb9b95d000776153))
* keep the pages working when a minion has no highstate ([ffd0993](https://github.com/PaulChristophel/agartha/commit/ffd0993ab8d2ceae4292e6f807b5c8312be6f5cf))
* repair file copies in playbooks, stuck pages and unclear errors ([5013d95](https://github.com/PaulChristophel/agartha/commit/5013d95f66347612e742437c7f3db09840db6d4b))

## [0.49.0](https://github.com/PaulChristophel/agartha/compare/v0.48.0...v0.49.0) (2026-12-21)


### Features

* branch rollouts and pass values between their steps ([c8922a0](https://github.com/PaulChristophel/agartha/commit/c8922a0306e913c41c4fa4b2084bded28f7a9d3d))

## [0.48.0](https://github.com/PaulChristophel/agartha/compare/v0.47.0...v0.48.0) (2026-12-21)


### Features

* fill device lists with inventory plugins of Ansible ([f83e06c](https://github.com/PaulChristophel/agartha/commit/f83e06cc59e4711e40e5344067ddf46dc34f3269))

## [0.47.0](https://github.com/PaulChristophel/agartha/compare/v0.46.0...v0.47.0) (2026-12-21)


### Features

* read credentials from HashiCorp Vault and 1Password ([7c56cb1](https://github.com/PaulChristophel/agartha/commit/7c56cb1880aa6f3efc2f197abfdfe8c0bffd1b8e))

## [0.46.0](https://github.com/PaulChristophel/agartha/compare/v0.45.0...v0.46.0) (2026-12-21)


### Features

* read Git repositories over SSH and keep device lists in Git ([c303c28](https://github.com/PaulChristophel/agartha/commit/c303c28da1f4d499b94112e8c9de3e8f3418388c))


### Bug Fixes

* let migrations wait longer for tables that are in use ([94c3b24](https://github.com/PaulChristophel/agartha/commit/94c3b24b8b0d0f30918a32f4bc2d305486995a7f))

## [0.45.0](https://github.com/PaulChristophel/agartha/compare/v0.44.0...v0.45.0) (2026-12-21)


### Features

* follow Git repositories and keep Ansible groups in inventories ([44639e5](https://github.com/PaulChristophel/agartha/commit/44639e539e561dbc6acd84273fd9bfa30c67009d))
* follow Git repositories and keep Ansible groups in inventories ([d037311](https://github.com/PaulChristophel/agartha/commit/d0373119af403c150b5ed165a02fb2cbdcbb80bf))

## [0.44.0](https://github.com/PaulChristophel/agartha/compare/v0.43.1...v0.44.0) (2026-12-21)


### Features

* use several SSH keys from a runner and handle key paths at import ([5bf7936](https://github.com/PaulChristophel/agartha/commit/5bf7936e9097e17587123b6a9f5b520b08b41a7d))

## [0.43.1](https://github.com/PaulChristophel/agartha/compare/v0.43.0...v0.43.1) (2026-12-21)


### Bug Fixes

* keep migrations from failing when another session replaces alter_time ([84f020b](https://github.com/PaulChristophel/agartha/commit/84f020b78454c7f9323d9d0b71717a70336fe411))
* keep migrations from failing when another session replaces alter_time ([d408c46](https://github.com/PaulChristophel/agartha/commit/d408c468afa6961231f87a267ab1ca01284f07f1))

## [0.43.0](https://github.com/PaulChristophel/agartha/compare/v0.42.0...v0.43.0) (2026-12-21)


### Features

* run playbooks on devices without a minion from a runner ([d08dae4](https://github.com/PaulChristophel/agartha/commit/d08dae4059b9f9dfad7abacb2995b1769ae8b699))
* run playbooks on devices without a minion from a runner ([c385295](https://github.com/PaulChristophel/agartha/commit/c3852955a35078e354f542cab79a2902572e80ff))

## [0.42.0](https://github.com/PaulChristophel/agartha/compare/v0.41.0...v0.42.0) (2026-12-21)


### Features

* share run history with teams, export and import, more playbook options ([54d10a0](https://github.com/PaulChristophel/agartha/commit/54d10a0f0541a8a8fa38652989a4d7f8856a9087))
* share run history with teams, export and import, more playbook options ([cabd88b](https://github.com/PaulChristophel/agartha/commit/cabd88b7cb6acfdb15738515b000ce00774a8bc4))

## [0.41.0](https://github.com/PaulChristophel/agartha/compare/v0.40.0...v0.41.0) (2026-12-21)


### Features

* add saved inventories ([26e4e78](https://github.com/PaulChristophel/agartha/commit/26e4e7890de1b7a01e1cde6f3248266b82bbdd9d))
* add saved inventories, teams and roles ([08fd6c5](https://github.com/PaulChristophel/agartha/commit/08fd6c5184d800117abe7d827793cd0d7322864f))
* add teams and roles ([871b0e6](https://github.com/PaulChristophel/agartha/commit/871b0e6a47050d91c7fc479f8a852a8961223349))

## [0.40.0](https://github.com/PaulChristophel/agartha/compare/v0.39.0...v0.40.0) (2026-12-21)


### Features

* add approval steps and Git webhooks ([b65df14](https://github.com/PaulChristophel/agartha/commit/b65df14dd4d87f371d115f34d001ead762fa85dc))
* add approval steps and Git webhooks ([f2fbdff](https://github.com/PaulChristophel/agartha/commit/f2fbdff3b30c6b36470db2b79cbe6bf45b34edc6))


### Bug Fixes

* keep database poolers from breaking queries after an update ([8f4f05f](https://github.com/PaulChristophel/agartha/commit/8f4f05fbbe95cf6ad1d7253f712ebf7f5bd32ae2))

## [0.39.0](https://github.com/PaulChristophel/agartha/compare/v0.38.0...v0.39.0) (2026-12-21)


### Features

* add staged rollouts ([7ebb203](https://github.com/PaulChristophel/agartha/commit/7ebb203ad1e487fef5b43e4144664b18facaf0ca))
* add staged rollouts ([48ffddb](https://github.com/PaulChristophel/agartha/commit/48ffddbb70bc5403dd3eb4569cc6d7bb4ac6dc38))

## [0.38.0](https://github.com/PaulChristophel/agartha/compare/v0.37.1...v0.38.0) (2026-12-21)


### Features

* encrypt credentials on their way to the Salt master ([fd88cd9](https://github.com/PaulChristophel/agartha/commit/fd88cd926daebfad8ec5f35ac8a9e81aeb125b92))
* encrypt credentials on their way to the Salt master ([f9bcb1b](https://github.com/PaulChristophel/agartha/commit/f9bcb1b8b853b3844c43a55cdd4095349ff076a8))

## [0.37.1](https://github.com/PaulChristophel/agartha/compare/v0.37.0...v0.37.1) (2026-12-21)


### Bug Fixes

* keep credentials out of the pillar cache of Salt 3008 ([e311338](https://github.com/PaulChristophel/agartha/commit/e311338f158d01a99459e07f789ba17b5f2b0b19))
* keep credentials out of the pillar cache of Salt 3008 ([2aab60f](https://github.com/PaulChristophel/agartha/commit/2aab60ff007624c22569c6438a533558a8992bcc))

## [0.37.0](https://github.com/PaulChristophel/agartha/compare/v0.36.0...v0.37.0) (2026-12-21)


### Features

* add a credential store for playbooks ([2eb08cf](https://github.com/PaulChristophel/agartha/commit/2eb08cf0d924e60c2fd154944a5f2daac349e9c5))
* add a credential store for playbooks ([b2cf347](https://github.com/PaulChristophel/agartha/commit/b2cf3471ccd2fbc685ec3f7a036c441273723cd4))


### Bug Fixes

* parse secret variables without an undeclared package ([3afe7b9](https://github.com/PaulChristophel/agartha/commit/3afe7b994e98e8637740d1c143ccd03e11b3f05b))
* render the API docs again ([09bfb4f](https://github.com/PaulChristophel/agartha/commit/09bfb4f1d9e1aa92b36f678ef104b2ae662d3432))

## [0.36.0](https://github.com/PaulChristophel/agartha/compare/v0.35.0...v0.36.0) (2026-12-20)


### Features

* make the lifetime of API tokens configurable ([709e475](https://github.com/PaulChristophel/agartha/commit/709e4755ae89d04a667ccebe25395562a7d38569))
* make the lifetime of API tokens configurable ([e4d94a2](https://github.com/PaulChristophel/agartha/commit/e4d94a2867701a7c732bba23933e05e957ee3455))

## [0.35.0](https://github.com/PaulChristophel/agartha/compare/v0.34.1...v0.35.0) (2026-12-20)


### Features

* add job surveys, one-click retry of failed minions and API tokens ([a23f03d](https://github.com/PaulChristophel/agartha/commit/a23f03d1adfd83c625544f6593b26514d0c1e17c))
* add job surveys, one-click retry of failed minions and API tokens ([4ec0de6](https://github.com/PaulChristophel/agartha/commit/4ec0de605e3a5d0ed188da67e8c993fbe4b6afe8))

## [0.34.1](https://github.com/PaulChristophel/agartha/compare/v0.34.0...v0.34.1) (2026-12-20)


### Bug Fixes

* send Salt a hash of the whole session token ([fcac9d0](https://github.com/PaulChristophel/agartha/commit/fcac9d015ed97ad371548adc483a84ace9774a2c))
* send Salt a hash of the whole session token ([4acaff4](https://github.com/PaulChristophel/agartha/commit/4acaff47f60709c1a50dd211f685ea39a958a344))

## [0.34.0](https://github.com/PaulChristophel/agartha/compare/v0.33.0...v0.34.0) (2026-12-20)


### Features

* schedule saved jobs, save playbook runs and send notifications ([783ce5e](https://github.com/PaulChristophel/agartha/commit/783ce5eb8f4a31ca98b97835f2b570cd07c57b35))
* schedule saved jobs, save playbook runs and send notifications ([91de7e5](https://github.com/PaulChristophel/agartha/commit/91de7e59bcd4d84448f8fcbbac2d89a7ebffaa4f))

## [0.33.0](https://github.com/PaulChristophel/agartha/compare/v0.32.0...v0.33.0) (2026-12-20)


### Features

* show the progress of playbooks on the Salt master and stop jobs ([02d88b4](https://github.com/PaulChristophel/agartha/commit/02d88b49e2ba6bc93ff9d68a900007c4bd85d313))
* show the progress of playbooks on the Salt master and stop jobs ([53f1a89](https://github.com/PaulChristophel/agartha/commit/53f1a894d502a0fc45fc93815f50f87ab2d64433))


### Bug Fixes

* hide Salt credentials in stored jobs ([ec9044d](https://github.com/PaulChristophel/agartha/commit/ec9044d846d4aa4d0e897696db8b940079a567f8))
* hide Salt credentials in stored jobs ([bf0b07f](https://github.com/PaulChristophel/agartha/commit/bf0b07f39859334e5bac9697a14cafba7582d601))
* offer playbook runs from the master only with full Salt access ([4dd0043](https://github.com/PaulChristophel/agartha/commit/4dd00433f440903cd048ea1fdd96c5ce93fb30bc))
* offer playbook runs from the master only with full Salt access ([413dbc4](https://github.com/PaulChristophel/agartha/commit/413dbc43b7edb1ee4d85127a9f784ef644eff510))

## [0.32.0](https://github.com/PaulChristophel/agartha/compare/v0.31.0...v0.32.0) (2026-12-20)


### Features

* let Salt decide who can run playbooks from the master ([5145442](https://github.com/PaulChristophel/agartha/commit/514544214147f747638a14de9df539ba6ec37850))
* let Salt decide who can run playbooks from the master ([d3938af](https://github.com/PaulChristophel/agartha/commit/d3938afc8b24f25439ddeb567768d54d3ee4768f))

## [0.31.0](https://github.com/PaulChristophel/agartha/compare/v0.30.0...v0.31.0) (2026-12-20)


### Features

* run playbooks from the Salt master ([234003a](https://github.com/PaulChristophel/agartha/commit/234003ab3ebfad051991ea76836ee3405aea870f))
* run playbooks from the Salt master ([5c79d43](https://github.com/PaulChristophel/agartha/commit/5c79d435bb79a1f1002ad3ac9adbf1a43e7eefc5))

## [0.30.0](https://github.com/PaulChristophel/agartha/compare/v0.29.1...v0.30.0) (2026-12-20)


### Features

* add Ansible to the minion's path with a systemd drop-in ([74087eb](https://github.com/PaulChristophel/agartha/commit/74087eb209d276a4dbabf77540d3931165a12c31))
* add Ansible to the minion's path with a systemd drop-in ([765ed09](https://github.com/PaulChristophel/agartha/commit/765ed097fde3130addb271c74cd8f61b20ba23e7))

## [0.29.1](https://github.com/PaulChristophel/agartha/compare/v0.29.0...v0.29.1) (2026-12-20)


### Bug Fixes

* keep playbook steps from timing out when minions are down ([da2bb44](https://github.com/PaulChristophel/agartha/commit/da2bb44950d05441346ff9f74b1c1051670ee11a))
* keep playbook steps from timing out when minions are down ([3a2eaa4](https://github.com/PaulChristophel/agartha/commit/3a2eaa44a9f232392ee52f5faeb5cbe0ccd44e2b))

## [0.29.0](https://github.com/PaulChristophel/agartha/compare/v0.28.0...v0.29.0) (2026-12-20)


### Features

* limit what users can read to the minions Salt lets them manage ([2b717a6](https://github.com/PaulChristophel/agartha/commit/2b717a613727457fa5ef15b7941112d5d571c74e))
* limit what users can read to the minions Salt lets them manage ([ac5f3f0](https://github.com/PaulChristophel/agartha/commit/ac5f3f05abf37fbd420ae1fd8ef9a4cbe4d359bc))


### Bug Fixes

* create the audit log table in databases with JSONB storage ([bf0b758](https://github.com/PaulChristophel/agartha/commit/bf0b758dd34e30067aa86a0e1d4b54df821de2d6))
* create the audit log table in databases with JSONB storage ([1592b54](https://github.com/PaulChristophel/agartha/commit/1592b5459a36ce6decd904439cf5e122e2824fe1))

## [0.28.0](https://github.com/PaulChristophel/agartha/compare/v0.27.0...v0.28.0) (2026-12-20)


### Features

* add single sign-on with CAS and OpenID Connect ([6e40661](https://github.com/PaulChristophel/agartha/commit/6e4066146944099f77b7e25fecf3b9cbb127deea))
* add single sign-on with CAS and OpenID Connect ([c510376](https://github.com/PaulChristophel/agartha/commit/c5103761acf4a081e95e819ee266ad527bf1eed1))


### Bug Fixes

* keep users signed in when Salt refuses a command ([47c4cd9](https://github.com/PaulChristophel/agartha/commit/47c4cd91eedbc76e166851d6510778ea63b36033))

## [0.27.0](https://github.com/PaulChristophel/agartha/compare/v0.26.0...v0.27.0) (2026-12-20)


### Features

* add a preferences page with dark mode and defaults ([b76b1b0](https://github.com/PaulChristophel/agartha/commit/b76b1b03fdcd1f1d71382f715fa6f2d26a284694))
* add a preferences page with dark mode and defaults ([cd271f3](https://github.com/PaulChristophel/agartha/commit/cd271f307c54ce60b3400cc2871180b93103aba9))

## [0.26.0](https://github.com/PaulChristophel/agartha/compare/v0.25.0...v0.26.0) (2026-12-20)


### Features

* record sign-ins and user actions in an audit log ([ced1554](https://github.com/PaulChristophel/agartha/commit/ced155497181e7d84f0b9a2a2309395e3c3770ed))
* record sign-ins and user actions in an audit log ([98d7573](https://github.com/PaulChristophel/agartha/commit/98d757377b91e2094400161585c332761bb1e185))

## [0.25.0](https://github.com/PaulChristophel/agartha/compare/v0.24.1...v0.25.0) (2026-12-19)


### Features

* edit, add and delete files in Ansible projects ([a20de78](https://github.com/PaulChristophel/agartha/commit/a20de78ea54fa28f545b6e2a9a816a9946ba827d))
* edit, add and delete files in Ansible projects ([b59d033](https://github.com/PaulChristophel/agartha/commit/b59d0338ac361b6a798e978901779095ce31894f))

## [0.24.1](https://github.com/PaulChristophel/agartha/compare/v0.24.0...v0.24.1) (2026-12-19)


### Bug Fixes

* keep migrations from locking Salt's cache table and failing on busy databases ([83a2842](https://github.com/PaulChristophel/agartha/commit/83a2842c1d219042d978e5b2c7aeb214b839f45f))
* keep migrations from locking Salt's cache table and failing on busy databases ([262e2da](https://github.com/PaulChristophel/agartha/commit/262e2daa28969213c45ae180f7ac31cc9e18d43d))

## [0.24.0](https://github.com/PaulChristophel/agartha/compare/v0.23.0...v0.24.0) (2026-12-19)


### Features

* install a project's requirements before its playbook runs ([aa070ec](https://github.com/PaulChristophel/agartha/commit/aa070ec717eb48e03ea7a0995cda99094c1fcdd8))
* run whole Ansible projects, choose groups and install Ansible ([b75df6b](https://github.com/PaulChristophel/agartha/commit/b75df6ba40d3e6a12af19dbb5b4fb9058a1f4443))
* run whole Ansible projects, choose groups and install Ansible ([04651f2](https://github.com/PaulChristophel/agartha/commit/04651f2d1828989a2e3796d5ddb7f17a6abae62a))

## [0.23.0](https://github.com/PaulChristophel/agartha/compare/v0.22.5...v0.23.0) (2026-12-19)


### Features

* save Salt jobs and run past jobs again ([0dad565](https://github.com/PaulChristophel/agartha/commit/0dad56539bd19f5fcbd477e19a1ef454587ba315))
* save Salt jobs and run past jobs again ([301591f](https://github.com/PaulChristophel/agartha/commit/301591fcd8d6e0e8869bcb122ceccb10b4f608cd))
* store Ansible playbooks and run them through Salt ([29eac7a](https://github.com/PaulChristophel/agartha/commit/29eac7a3bb9b0dbe44b310ac77c2f7a7e3a1fc78))
* store Ansible playbooks and run them through Salt ([a8ec41a](https://github.com/PaulChristophel/agartha/commit/a8ec41a02f8bcc0e4fadd9f04e8850d6a84cf839))

## [0.22.5](https://github.com/PaulChristophel/agartha/compare/v0.22.4...v0.22.5) (2026-12-19)


### Bug Fixes

* bind JSON filter, column and sort values in minion and cache queries ([da83bc0](https://github.com/PaulChristophel/agartha/commit/da83bc0245eaeed99b631cc51d2c5ad7c97a31cd))
* bind JSON filter, column and sort values in minion and cache queries ([127cb74](https://github.com/PaulChristophel/agartha/commit/127cb74677adbf995fea99a8e897d21e30512a48))
* sort minion columns by type and keep minions without the value ([3d097aa](https://github.com/PaulChristophel/agartha/commit/3d097aaf5184ffff6c470af3deb6da057270abe2))
* sort minion columns by type and keep minions without the value ([890f0aa](https://github.com/PaulChristophel/agartha/commit/890f0aa116f951ea9069b12588887a9ea989e0dd))

## [0.22.4](https://github.com/PaulChristophel/agartha/compare/v0.22.3...v0.22.4) (2026-12-19)


### Bug Fixes

* link job IDs on details pages to the job ([4df981d](https://github.com/PaulChristophel/agartha/commit/4df981d9edc05b378815a7977dc1e797c996c7e7))
* link job IDs on details pages to the job ([69cc0b7](https://github.com/PaulChristophel/agartha/commit/69cc0b78ea181bf80688d18fb6f49f66f5795f9a))

## [0.22.3](https://github.com/PaulChristophel/agartha/compare/v0.22.2...v0.22.3) (2026-12-19)


### Bug Fixes

* login, icon, page status and batch timeout bugs ([ffae05c](https://github.com/PaulChristophel/agartha/commit/ffae05cde908acedc77f272e12d14e705d506f26))
* serve frontend pages with status 200 instead of 404 ([f2a2df3](https://github.com/PaulChristophel/agartha/commit/f2a2df31f7af81ef97ca2c3b76cc82bf8c2186d7))
* show blocked icons and sign in when Enter is pressed ([0bf8228](https://github.com/PaulChristophel/agartha/commit/0bf82287a4558f151f5204db8d577be1f98e35ec))
* wait 30 seconds for slow minions in a batch by default ([49a004e](https://github.com/PaulChristophel/agartha/commit/49a004e80d38aa6f0a429bffb2da969f8fbf0af8))

## [0.22.2](https://github.com/PaulChristophel/agartha/compare/v0.22.1...v0.22.2) (2026-12-19)


### Bug Fixes

* print nothing for empty strings in Salt output, like Salt does ([f1e92b8](https://github.com/PaulChristophel/agartha/commit/f1e92b8d00eba6219428afd0cd687d834d2eb48d))
* stop Salt commands over 30 seconds from failing and running twice ([daedf1d](https://github.com/PaulChristophel/agartha/commit/daedf1de98c72181120fc46113931ed674f80ea3))
* stop Salt commands over 30 seconds from failing and running twice ([d3a875a](https://github.com/PaulChristophel/agartha/commit/d3a875a40ae1198bb0baef21cef56eefb5d8a2f8))

## [0.22.1](https://github.com/PaulChristophel/agartha/compare/v0.22.0...v0.22.1) (2026-12-19)


### Bug Fixes

* stop the account menu from crashing the app ([4d6eb8c](https://github.com/PaulChristophel/agartha/commit/4d6eb8cf54e1c00ec2f340120caf65704d676d03))

## [0.22.0](https://github.com/PaulChristophel/agartha/compare/v0.21.0...v0.22.0) (2026-12-19)


### Features

* add a Salt CLI console and Salt-style output ([ad1c3cb](https://github.com/PaulChristophel/agartha/commit/ad1c3cb9fce3cdfe4ce6121b03b6a70df15aa118))
* add a Salt CLI console and Salt-style output ([f2869bd](https://github.com/PaulChristophel/agartha/commit/f2869bda56dd2da7b5d49ffb0269ec36f83944ab))

## [0.21.0](https://github.com/PaulChristophel/agartha/compare/v0.20.7...v0.21.0) (2026-12-19)


### Miscellaneous Chores

* **deps:** upgrade to React 19, MUI 9, Vite 8 and js-yaml 5 ([8d98f65](https://github.com/PaulChristophel/agartha/commit/8d98f6585dae746dd03b0143f98dfd475268cb44))

## [0.20.7](https://github.com/PaulChristophel/agartha/compare/v0.20.6...v0.20.7) (2026-12-19)


### Miscellaneous Chores

* **bump:** dependencies ([62be6ad](https://github.com/PaulChristophel/agartha/commit/62be6ad7b8c14d607fba4a9b9ed9fe7c9e2295cb))

## [0.20.6](https://github.com/PaulChristophel/agartha/compare/v0.20.5...v0.20.6) (2026-12-10)


### Miscellaneous Chores

* **bump:** dependencies ([f6cea37](https://github.com/PaulChristophel/agartha/commit/f6cea37d026a2b62c6e1c7e0169ad4541332f5a6))

## [0.20.5](https://github.com/PaulChristophel/agartha/compare/v0.20.4...v0.20.5) (2026-12-02)


### Miscellaneous Chores

* **bump:** dependencies ([6654d26](https://github.com/PaulChristophel/agartha/commit/6654d26ac71c0093e9568fef2994396d959c5027))
* **bump:** dependencies ([a3848c7](https://github.com/PaulChristophel/agartha/commit/a3848c7eacd6fba53b8622fa19f21316c5377b16))

## [0.20.4](https://github.com/PaulChristophel/agartha/compare/v0.20.3...v0.20.4) (2026-11-30)


### Miscellaneous Chores

* **bump:** dependencies ([3a4c239](https://github.com/PaulChristophel/agartha/commit/3a4c239c96819f958e172b0186d6a1c1e1201610))

## [0.20.3](https://github.com/PaulChristophel/agartha/compare/v0.20.2...v0.20.3) (2026-10-27)


### Bug Fixes

* use cache bank names for minion tab labels ([c5cc4a2](https://github.com/PaulChristophel/agartha/commit/c5cc4a20011396e0a03014fd2e3c7d9008660651))

## [0.20.2](https://github.com/PaulChristophel/agartha/compare/v0.20.1...v0.20.2) (2026-10-27)


### Bug Fixes

* support both minion cache layouts in detail tabs ([029abfe](https://github.com/PaulChristophel/agartha/commit/029abfe6eebc6329f73ebbd6b82e17b9253ef9fc))
* support both minion cache layouts in detail tabs ([48f2670](https://github.com/PaulChristophel/agartha/commit/48f267074e0d0e2ffed19f97a8a78c2050ce6a9f))

## [0.20.1](https://github.com/PaulChristophel/agartha/compare/v0.20.0...v0.20.1) (2026-10-23)


### Miscellaneous Chores

* Update dependencies ([5870e13](https://github.com/PaulChristophel/agartha/commit/5870e1351c51f3cedf3f9bf46936e188e9745220))

## [0.20.0](https://github.com/PaulChristophel/agartha/compare/v0.19.4...v0.20.0) (2026-10-02)


### Features

* bump dependencies ([61d1b5e](https://github.com/PaulChristophel/agartha/commit/61d1b5e2e78848bd6fb94c04a8a1b5332bfb1d82))

## [0.19.4](https://github.com/PaulChristophel/agartha/compare/v0.19.3...v0.19.4) (2026-09-22)


### Bug Fixes

* bump dependencies and actions ([c5d1609](https://github.com/PaulChristophel/agartha/commit/c5d160976feb9683169f64cf9b0fba0c81e09820))

## [0.19.3](https://github.com/PaulChristophel/agartha/compare/v0.19.2...v0.19.3) (2026-09-15)


### Bug Fixes

* bump dependencies ([e1f8459](https://github.com/PaulChristophel/agartha/commit/e1f8459babb31c169fc5785b59477f83fbeb7b67))
* rebuild with latest node ([d992ca7](https://github.com/PaulChristophel/agartha/commit/d992ca75f1fa6e960cfeacd1fb4022feb16d99ff))

## [0.19.2](https://github.com/PaulChristophel/agartha/compare/v0.19.1...v0.19.2) (2026-09-10)


### Bug Fixes

* bump dependencies ([16fb92e](https://github.com/PaulChristophel/agartha/commit/16fb92ed387d29e59e5156f12b69f6d8add01605))
* bump dependencies ([1bd6448](https://github.com/PaulChristophel/agartha/commit/1bd6448ab634d4452f91a8f7bef0628cc596e04a))

## [0.19.1](https://github.com/PaulChristophel/agartha/compare/v0.19.0...v0.19.1) (2026-09-08)


### Bug Fixes

* bump dependencies. ([945eeee](https://github.com/PaulChristophel/agartha/commit/945eeeeedb178067abdcc8f59fdf6d8179a5de67))

## [0.19.0](https://github.com/PaulChristophel/agartha/compare/v0.18.1...v0.19.0) (2026-09-04)


### Features

* Add a unified job-detail endpoint ([8086175](https://github.com/PaulChristophel/agartha/commit/8086175184f3c939affc6e78bb329a36c5745dd4))

## [0.18.1](https://github.com/PaulChristophel/agartha/compare/v0.18.0...v0.18.1) (2026-09-04)


### Bug Fixes

* Add user controlled and automatic refreshing for materialized-view-backed dropdowns on the returns page ([dca7583](https://github.com/PaulChristophel/agartha/commit/dca7583cd2f1670b03eb8b42d371a3c10818471e))
* Add user controlled and automatic refreshing for materialized-view-backed dropdowns on the returns page ([787d004](https://github.com/PaulChristophel/agartha/commit/787d004a2d763ca44ba0a45b4c2f5dc9b372451b))

## [0.18.0](https://github.com/PaulChristophel/agartha/compare/v0.17.1...v0.18.0) (2026-09-04)


### Features

* Add user controlled and automatic refreshing for materialized-view-backed dropdowns ([b218b5d](https://github.com/PaulChristophel/agartha/commit/b218b5d718d92069b7dcde745c861ef884b8e77e))


### Bug Fixes

* remove default values in filters ([1a2e95a](https://github.com/PaulChristophel/agartha/commit/1a2e95ab7d12b8db308672cc265edf19319273d1))
* typeahead in comparison/operator fields. ([1a2e95a](https://github.com/PaulChristophel/agartha/commit/1a2e95ab7d12b8db308672cc265edf19319273d1))

## [0.17.1](https://github.com/PaulChristophel/agartha/compare/v0.17.0...v0.17.1) (2026-09-03)


### Features

* update types ([4ef9ec7](https://github.com/PaulChristophel/agartha/commit/4ef9ec7082a44d51aa2f63c57711bf682987df9a))


### Bug Fixes

* Fix dependabot https://github.com/PaulChristophel/agartha/security/dependabot/11 ([f6100a1](https://github.com/PaulChristophel/agartha/commit/f6100a1a4cd1541bb4023caf20e4bf78097cbd5b))
* Fix dependabot https://github.com/PaulChristophel/agartha/security/dependabot/41 ([3691cb8](https://github.com/PaulChristophel/agartha/commit/3691cb8974f12c3465fa3ccb12999bb7a6016ab7))


### Miscellaneous Chores

* Fix dependabot alerts and update dependencies ([a1c99e0](https://github.com/PaulChristophel/agartha/commit/a1c99e0898724fd0eb171b460282d1a7ef666706))

## [0.17.0](https://github.com/PaulChristophel/agartha/compare/v0.16.2...v0.17.0) (2026-09-03)


### Miscellaneous Chores

* Update out of date packages and dependencies ([754aeb9](https://github.com/PaulChristophel/agartha/commit/754aeb9256a17301735079730577046de0b04e70))
* Update out of date packages and dependencies ([fc08ba1](https://github.com/PaulChristophel/agartha/commit/fc08ba14540211990a47be95d7ed39755ca85bec))

## [0.16.2](https://github.com/PaulChristophel/agartha/compare/v0.16.1...v0.16.2) (2026-09-03)


### Miscellaneous Chores

* release 0.16.2 ([208540d](https://github.com/PaulChristophel/agartha/commit/208540dd0aef7511ad1738981f0996387e0293de))

## [0.16.1](https://github.com/PaulChristophel/agartha/compare/v0.16.0...v0.16.1) (2026-08-31)


### Features

* Allow filtering jids/events/returns via jsonb ([4098a7b](https://github.com/PaulChristophel/agartha/commit/4098a7beeb1cc394d8f64d8558a63a970cde5872))

## [0.16.0](https://github.com/PaulChristophel/agartha/compare/v0.15.1...v0.16.0) (2026-08-31)


### Features

* More agent tweaks ([2d601d5](https://github.com/PaulChristophel/agartha/commit/2d601d55f1edc995a5dd0fc11028cd30a81c6dc5))

## [0.15.1](https://github.com/PaulChristophel/agartha/compare/v0.15.0...v0.15.1) (2026-08-28)


### Bug Fixes

* support application schemas in conformity migration ([e7f021b](https://github.com/PaulChristophel/agartha/commit/e7f021b21c618e973d6065a3410453c6eb3ea3ad))

## [0.15.0](https://github.com/PaulChristophel/agartha/compare/v0.14.2...v0.15.0) (2026-08-28)


### Miscellaneous Chores

* **ci:** migrate to pnpm/setup ([e752d4a](https://github.com/PaulChristophel/agartha/commit/e752d4a50e746d78915a52460bb1fe0400f97ea5))

## [0.14.2](https://github.com/PaulChristophel/agartha/compare/v0.14.1...v0.14.2) (2026-08-27)


### Miscellaneous Chores

* modernize Go maintenance helpers ([d0db687](https://github.com/PaulChristophel/agartha/commit/d0db687d7d0e915f993ba460788286ce5b3884ee))

## [0.14.1](https://github.com/PaulChristophel/agartha/compare/v0.14.0...v0.14.1) (2026-08-17)


### Miscellaneous Chores

* **deps:** upgrade dependencies ([9ec8429](https://github.com/PaulChristophel/agartha/commit/9ec8429d322d9da3e33b6c77712c3f24b97b43fb))

## [0.14.0](https://github.com/PaulChristophel/agartha/compare/v0.13.3...v0.14.0) (2026-08-11)


### Features

* add pillar sorting to minions ([6b45a3a](https://github.com/PaulChristophel/agartha/commit/6b45a3a761c9fe07079ab879cc491a8ed100b66a))
* add pillar sorting to minions ([629ceca](https://github.com/PaulChristophel/agartha/commit/629ceca96976fb75d9c69d1bde16ccfaf8aa1e2e))

## [0.13.3](https://github.com/PaulChristophel/agartha/compare/v0.13.2...v0.13.3) (2026-08-07)


### Tests

* add route authorization coverage ([f3dcb75](https://github.com/PaulChristophel/agartha/commit/f3dcb752a798867941d91d3bd4bf1864cf79a485))

## [0.13.2](https://github.com/PaulChristophel/agartha/compare/v0.13.1...v0.13.2) (2026-08-07)


### Performance Improvements

* reduce frontend bundle weight ([b482d1f](https://github.com/PaulChristophel/agartha/commit/b482d1f2dea2037691f8090445e010e4efa250ed))
* reduce frontend bundle weight ([7ce9dbb](https://github.com/PaulChristophel/agartha/commit/7ce9dbbd8c2545e1b5f460718882c5ecb51a8005))

## [0.13.1](https://github.com/PaulChristophel/agartha/compare/v0.13.0...v0.13.1) (2026-08-07)


### Bug Fixes

* clear legacy authentication cookie ([849353e](https://github.com/PaulChristophel/agartha/commit/849353e84a4164d9115f2566b9798e2493e259cd))
* clear legacy authentication cookie ([6d52996](https://github.com/PaulChristophel/agartha/commit/6d529963d6657895dc523ade2212e9e76d174222))

## [0.13.0](https://github.com/PaulChristophel/agartha/compare/v0.12.1...v0.13.0) (2026-08-07)


### Features

* consolidate frontend sessions and data access ([9076b8e](https://github.com/PaulChristophel/agartha/commit/9076b8eb427fbc6f56412521de7b8beea2c27825))
* consolidate frontend sessions and data access ([33817d9](https://github.com/PaulChristophel/agartha/commit/33817d95427dfb4881de95828967bbfc884d4282))


### Documentation

* Fix changelog ([433e1e5](https://github.com/PaulChristophel/agartha/commit/433e1e57d87789e5f893951908cdf1f85caa4d9b))
* Fix changelog ([04722ed](https://github.com/PaulChristophel/agartha/commit/04722ed2ddd460067e047eda0f670f18470e68d7))


### Miscellaneous Chores

* **deps:** upgrade dependencies ([c0684f3](https://github.com/PaulChristophel/agartha/commit/c0684f318683f7c321c85f7d82b1e4bbd1f9ebcd))
* **deps:** upgrade dependencies ([0e6350f](https://github.com/PaulChristophel/agartha/commit/0e6350f23977a5547e21fd25c75a42dddeb46ee1))

## [0.12.1](https://github.com/PaulChristophel/agartha/compare/v0.12.1...v0.12.1) (2026-08-06)

### server/api/v1/netapi/netapi.go

* 169:11: ST1005: error strings should not be capitalized (staticcheck) ([8282371](https://github.com/PaulChristophel/agartha/commit/8282371a495e64c9a6593fe3583a9d39724097a8))

### Features

* enforce Salt permission-based authorization ([bcb3b14](https://github.com/PaulChristophel/agartha/commit/bcb3b14fdddf7bd476c5ac5895a6569bace64a8a))

### Miscellaneous Chores

* **deps:** upgrade dependencies ([45232da](https://github.com/PaulChristophel/agartha/commit/45232da66e8a1f37f3abbbd38dc980ffa1f87634))
* **deps:** upgrade dependencies ([822a31e](https://github.com/PaulChristophel/agartha/commit/822a31e9e593b726a425506f51337c0d4023d848))

## [0.12.0](https://github.com/PaulChristophel/agartha/compare/v0.11.3...v0.12.0) (2026-07-22)


### Features

* automate semantic releases ([4acdeb3](https://github.com/PaulChristophel/agartha/commit/4acdeb3e333db6f4d458ff80a079bfbf6cb41d8f))
* automate validated image releases ([58b6b63](https://github.com/PaulChristophel/agartha/commit/58b6b6352965077bd5b7760f5add3187039160d8))


### Bug Fixes

* harden authentication boundaries ([c31cd61](https://github.com/PaulChristophel/agartha/commit/c31cd61c410f2dd94102c7a168079ce6499c6824))
* harden authentication boundaries ([d7ab004](https://github.com/PaulChristophel/agartha/commit/d7ab0049078fd4115c6c8968a6f3ebc338c9a78f))
* prepare generated assets before go checks ([284e032](https://github.com/PaulChristophel/agartha/commit/284e032650a99d397192616cd06ae0f65f0cccc4))
