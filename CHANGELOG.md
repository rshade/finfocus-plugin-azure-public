# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.2](https://github.com/rshade/finfocus-plugin-azure-public/compare/v0.3.1...v0.3.2) (2026-12-31)


### Features

* **pricing:** parse Bicep and ARM templates ([#179](https://github.com/rshade/finfocus-plugin-azure-public/issues/179)) ([f899534](https://github.com/rshade/finfocus-plugin-azure-public/commit/f89953454c997c7dffbd784fcd7aef166293f3e9))


### Bug Fixes

* **deps:** update go dependencies ([#174](https://github.com/rshade/finfocus-plugin-azure-public/issues/174)) ([f063526](https://github.com/rshade/finfocus-plugin-azure-public/commit/f0635267155c591000693068c126fedae13aac53))

## [0.3.1](https://github.com/rshade/finfocus-plugin-azure-public/compare/v0.3.0...v0.3.1) (2026-12-27)


### Features

* **pricing:** price the AKS default node pool, so AKS totals rise ([60c9e52](https://github.com/rshade/finfocus-plugin-azure-public/commit/60c9e528960aa65a4e7ecd21c0654bac1e516117)), refs [#164](https://github.com/rshade/finfocus-plugin-azure-public/issues/164)
* **pricing:** resolve more azurerm types and read nested blocks ([#170](https://github.com/rshade/finfocus-plugin-azure-public/issues/170)) ([f1cf63f](https://github.com/rshade/finfocus-plugin-azure-public/commit/f1cf63f0e1f4c1908e038dbe0d51c12161e1e255)), refs [#165](https://github.com/rshade/finfocus-plugin-azure-public/issues/165)


### Bug Fixes

* **pricing:** read Azure's Win product names as Windows VMs ([#166](https://github.com/rshade/finfocus-plugin-azure-public/issues/166)) ([ae6b1c7](https://github.com/rshade/finfocus-plugin-azure-public/commit/ae6b1c759400536e7863a0557de944f08836a4a8))
* **pricing:** refuse an AKS cluster whose node pool is unknown ([#172](https://github.com/rshade/finfocus-plugin-azure-public/issues/172)) ([6ca75c0](https://github.com/rshade/finfocus-plugin-azure-public/commit/6ca75c0c9260d19fdce79d32cf509e0e6ea0f857))

## [0.3.0](https://github.com/rshade/finfocus-plugin-azure-public/compare/v0.2.0...v0.3.0) (2026-12-26)


### Features

* **pricing:** recommend newer VM series and warn of retirements ([#162](https://github.com/rshade/finfocus-plugin-azure-public/issues/162)) ([2b05aad](https://github.com/rshade/finfocus-plugin-azure-public/commit/2b05aadc935ecf86800d95dc249202f9cb4af5a3)), refs [#121](https://github.com/rshade/finfocus-plugin-azure-public/issues/121)


### Bug Fixes

* **pricing:** skip Cloud Services rows in VM quotes ([2b05aad](https://github.com/rshade/finfocus-plugin-azure-public/commit/2b05aadc935ecf86800d95dc249202f9cb4af5a3))


### Documentation

* **roadmap:** allow recommendations based on public prices ([#160](https://github.com/rshade/finfocus-plugin-azure-public/issues/160)) ([b75f0c6](https://github.com/rshade/finfocus-plugin-azure-public/commit/b75f0c6b0f9e7a40450c1fdfd619ae57eebed52f))

## [0.2.0](https://github.com/rshade/finfocus-plugin-azure-public/compare/v0.1.1...v0.2.0) (2026-12-25)


### Features

* **ci:** check weekly that azure price meters still match ([#155](https://github.com/rshade/finfocus-plugin-azure-public/issues/155)) ([b4f29d0](https://github.com/rshade/finfocus-plugin-azure-public/commit/b4f29d0883fb7240c55fd4705e2194a51119d648)), refs [#136](https://github.com/rshade/finfocus-plugin-azure-public/issues/136)
* **policy:** add an optional AKS support policy rule ([#158](https://github.com/rshade/finfocus-plugin-azure-public/issues/158)) ([7adc0c8](https://github.com/rshade/finfocus-plugin-azure-public/commit/7adc0c8637a3bee9c938fb66b1da4210eabd69f2))
* **pricing:** price Application Gateway, Firewall, Bastion and VPN Gateway ([#150](https://github.com/rshade/finfocus-plugin-azure-public/issues/150)) ([0443e03](https://github.com/rshade/finfocus-plugin-azure-public/commit/0443e03b46a384d8cc2fe6a896cf177b6001653c))
* **pricing:** price Azure Redis and Container Registry ([#152](https://github.com/rshade/finfocus-plugin-azure-public/issues/152)) ([c0cff60](https://github.com/rshade/finfocus-plugin-azure-public/commit/c0cff60b9909ccf0d498d1aa80c92985d66573ef)), refs [#132](https://github.com/rshade/finfocus-plugin-azure-public/issues/132)
* **pricing:** price NAT Gateway and public IP addresses ([dc1a4c8](https://github.com/rshade/finfocus-plugin-azure-public/commit/dc1a4c8b75ec0e71b9446d03b9c5cd4619bc9e56))
* **pricing:** price PostgreSQL and MySQL Flexible Server ([#151](https://github.com/rshade/finfocus-plugin-azure-public/issues/151)) ([c2135d2](https://github.com/rshade/finfocus-plugin-azure-public/commit/c2135d28434adb0e51ca4f5ad069b9b76d018e61)), refs [#131](https://github.com/rshade/finfocus-plugin-azure-public/issues/131)
* **pricing:** price provisioned Azure AI deployments ([#153](https://github.com/rshade/finfocus-plugin-azure-public/issues/153)) ([684675d](https://github.com/rshade/finfocus-plugin-azure-public/commit/684675d04640871a1442d1ea06450249f4bcdcc4))
* **pricing:** report AKS support costs for the cluster's version ([58f357f](https://github.com/rshade/finfocus-plugin-azure-public/commit/58f357ff7b0db243cf30790daffb3ae8e8f614df)), refs [#120](https://github.com/rshade/finfocus-plugin-azure-public/issues/120)
* **pricing:** report Windows VM cost with both licence options ([#145](https://github.com/rshade/finfocus-plugin-azure-public/issues/145)) ([350d56e](https://github.com/rshade/finfocus-plugin-azure-public/commit/350d56e93fd909ebba4a401dd3a3d4a6a332e348)), refs [#135](https://github.com/rshade/finfocus-plugin-azure-public/issues/135)
* **pricing:** resolve azurerm Terraform types so plans are priced ([#140](https://github.com/rshade/finfocus-plugin-azure-public/issues/140)) ([89fd1bb](https://github.com/rshade/finfocus-plugin-azure-public/commit/89fd1bb4624d4459626a9a954e3a5f5f3aede9dd))
* **pricing:** return zero cost for resources with no direct charge ([4c31a90](https://github.com/rshade/finfocus-plugin-azure-public/commit/4c31a90d7732a88b8f603afc97ad61711be0e23f)), refs [#133](https://github.com/rshade/finfocus-plugin-azure-public/issues/133)


### Bug Fixes

* **ci:** track the Vale vocabulary and fail on Vale runtime errors ([#110](https://github.com/rshade/finfocus-plugin-azure-public/issues/110)) ([e1bb987](https://github.com/rshade/finfocus-plugin-azure-public/commit/e1bb98755fbc9d78d391c38c64e18fd11545ac22))
* **pricing:** include the SQL licence in SQL Database estimates ([#143](https://github.com/rshade/finfocus-plugin-azure-public/issues/143)) ([fdc59e4](https://github.com/rshade/finfocus-plugin-azure-public/commit/fdc59e402150db74977c05ec3fe9e1c9c6a4f57c))
* **pricing:** keep prices whose end date is in the future ([#154](https://github.com/rshade/finfocus-plugin-azure-public/issues/154)) ([918ceb2](https://github.com/rshade/finfocus-plugin-azure-public/commit/918ceb21aade8ee496ef608b03199d9973ca227f))
* **pricing:** price inline AKS node pools and default the tier to Free ([#141](https://github.com/rshade/finfocus-plugin-azure-public/issues/141)) ([1707637](https://github.com/rshade/finfocus-plugin-azure-public/commit/1707637e264fa903cbb45952cac40ffe87ddc6a3)), refs [#118](https://github.com/rshade/finfocus-plugin-azure-public/issues/118)
* **pricing:** price native Windows scale sets as Windows ([#147](https://github.com/rshade/finfocus-plugin-azure-public/issues/147)) ([847160e](https://github.com/rshade/finfocus-plugin-azure-public/commit/847160e1cb3d3f1d4462ccf03c5be3deb1ffcbe3))


### Documentation

* add the FinFocus logo to the README ([#122](https://github.com/rshade/finfocus-plugin-azure-public/issues/122)) ([00bda92](https://github.com/rshade/finfocus-plugin-azure-public/commit/00bda92bce5796784a5416041c79527d2c79dca4))
* link the Azure Retail Prices API and FinFocus from the README ([#116](https://github.com/rshade/finfocus-plugin-azure-public/issues/116)) ([d9d25a0](https://github.com/rshade/finfocus-plugin-azure-public/commit/d9d25a05b9e957ed85955b0cdb83119fb0001c4c))
* link the FinFocus docs at finfocus.dev ([#117](https://github.com/rshade/finfocus-plugin-azure-public/issues/117)) ([0b7cd78](https://github.com/rshade/finfocus-plugin-azure-public/commit/0b7cd78c209717ec65dcdb04cb7db5c40d50952e))
* **openspec:** name spec tests on a Tested by line, as the other plugins do ([#127](https://github.com/rshade/finfocus-plugin-azure-public/issues/127)) ([9f216cf](https://github.com/rshade/finfocus-plugin-azure-public/commit/9f216cf6136f70aea3596f3bdf473050e0e37712))
* put code names in code spans and spell SKU in capitals ([#159](https://github.com/rshade/finfocus-plugin-azure-public/issues/159)) ([143ab60](https://github.com/rshade/finfocus-plugin-azure-public/commit/143ab6085ba7c100fcabe42b576d51d294bca8c9))
* **readme:** link FinFocus to finfocus.dev ([#125](https://github.com/rshade/finfocus-plugin-azure-public/issues/125)) ([899ecaf](https://github.com/rshade/finfocus-plugin-azure-public/commit/899ecaf021480c22a3c425e482e48ee061cb7997))
* **roadmap:** sync with GitHub and remove finished task files ([#139](https://github.com/rshade/finfocus-plugin-azure-public/issues/139)) ([522ac85](https://github.com/rshade/finfocus-plugin-azure-public/commit/522ac85a9e0b6f6507f345ffed36cff516122f2a))
* teach Vale common tech words and skip archived changes ([#157](https://github.com/rshade/finfocus-plugin-azure-public/issues/157)) ([04534fe](https://github.com/rshade/finfocus-plugin-azure-public/commit/04534fe7218e216723a61d7eccf6b206dc53b17e))

## [0.1.1](https://github.com/rshade/finfocus-plugin-azure-public/compare/v0.1.0...v0.1.1) (2026-10-05)


### Bug Fixes

* **ci:** wrap a long test line and show failing spec test output ([c1656c2](https://github.com/rshade/finfocus-plugin-azure-public/commit/c1656c2fb579ff8fbe964545061578b2ce0c65b8))
* **deps:** adopt finfocus-spec v0.7.5 so unserved RPCs report Unimplemented ([17069a2](https://github.com/rshade/finfocus-plugin-azure-public/commit/17069a207167c0f7ec3059d0c7f3983d884a24c5))
* **release:** bump the version GetPluginInfo reports on each release ([76b43d0](https://github.com/rshade/finfocus-plugin-azure-public/commit/76b43d0b33f24676ec0344e7b648a7b408016df9)), closes [#106](https://github.com/rshade/finfocus-plugin-azure-public/issues/106)
* **release:** tag releases as vX.Y.Z so GoReleaser can publish them ([#98](https://github.com/rshade/finfocus-plugin-azure-public/issues/98)) ([d5843b0](https://github.com/rshade/finfocus-plugin-azure-public/commit/d5843b0a07e338056a36758410615a6b5a8b5a65))


### Documentation

* **release:** record the commit override marker trap ([2491a0c](https://github.com/rshade/finfocus-plugin-azure-public/commit/2491a0cb6d9a7bd5834d768be6e8b23a6b5580a8)), closes [#106](https://github.com/rshade/finfocus-plugin-azure-public/issues/106)
* **roadmap:** sync with GitHub after the v0.1.0 cut ([#96](https://github.com/rshade/finfocus-plugin-azure-public/issues/96)) ([9aef655](https://github.com/rshade/finfocus-plugin-azure-public/commit/9aef655c54e4b62167a4bfb69b8bceea51135aa2))

## 0.1.0 (2026-10-04)


### Features

* **azureclient:** add Azure Retail Prices API data models ([#28](https://github.com/rshade/finfocus-plugin-azure-public/issues/28)) ([4e1ba46](https://github.com/rshade/finfocus-plugin-azure-public/commit/4e1ba46402c12cdaf2e105832a28419189381862)), closes [#8](https://github.com/rshade/finfocus-plugin-azure-public/issues/8)
* **azureclient:** add cache key normalization with eviction logging and TTL config ([#34](https://github.com/rshade/finfocus-plugin-azure-public/issues/34)) ([b1a6a3a](https://github.com/rshade/finfocus-plugin-azure-public/commit/b1a6a3a39979a3802504e43d2aa3637c86594a8b)), closes [#14](https://github.com/rshade/finfocus-plugin-azure-public/issues/14)
* **azureclient:** add comprehensive error handling for Azure API failures ([#30](https://github.com/rshade/finfocus-plugin-azure-public/issues/30)) ([b99f20f](https://github.com/rshade/finfocus-plugin-azure-public/commit/b99f20fbe67c6ff6f9b0ded9728cab159ae4b141)), closes [#11](https://github.com/rshade/finfocus-plugin-azure-public/issues/11)
* **azureclient:** add HTTP client with retry for Azure Retail Prices API ([#27](https://github.com/rshade/finfocus-plugin-azure-public/issues/27)) ([dbc2444](https://github.com/rshade/finfocus-plugin-azure-public/commit/dbc24449d51abcd2db69a0a7db269717389dae72)), closes [#7](https://github.com/rshade/finfocus-plugin-azure-public/issues/7)
* **azureclient:** add OData filter query builder with fluent API ([#31](https://github.com/rshade/finfocus-plugin-azure-public/issues/31)) ([ba74e33](https://github.com/rshade/finfocus-plugin-azure-public/commit/ba74e33f77de541b16154c261a89cbef1e7db2ee)), closes [#9](https://github.com/rshade/finfocus-plugin-azure-public/issues/9)
* **azureclient:** add pagination handler with safety limit and progress logging ([#32](https://github.com/rshade/finfocus-plugin-azure-public/issues/32)) ([9885a80](https://github.com/rshade/finfocus-plugin-azure-public/commit/9885a80c8e0322331255017239a81f553b458fba)), closes [#10](https://github.com/rshade/finfocus-plugin-azure-public/issues/10)
* **azureclient:** add thread-safe in-memory LRU cache with TTL ([#33](https://github.com/rshade/finfocus-plugin-azure-public/issues/33)) ([f7a9b67](https://github.com/rshade/finfocus-plugin-azure-public/commit/f7a9b678181027808e5eec4eeeef7cdcfd54f25b)), closes [#12](https://github.com/rshade/finfocus-plugin-azure-public/issues/12)
* **azureclient:** complete cache layer with TTL eviction and observability ([#36](https://github.com/rshade/finfocus-plugin-azure-public/issues/36)) ([1832dfd](https://github.com/rshade/finfocus-plugin-azure-public/commit/1832dfd201bc9e4078adab89e74077fb7d7f640b)), closes [#13](https://github.com/rshade/finfocus-plugin-azure-public/issues/13) [#15](https://github.com/rshade/finfocus-plugin-azure-public/issues/15)
* **build:** implement makefile build system with version injection ([#22](https://github.com/rshade/finfocus-plugin-azure-public/issues/22)) ([aac482c](https://github.com/rshade/finfocus-plugin-azure-public/commit/aac482cff1eacdd0d05fca1d4e56af9248d8c9b5)), closes [#2](https://github.com/rshade/finfocus-plugin-azure-public/issues/2)
* **estimation:** add cost conversion utilities for hourly/monthly/yearly rates ([#35](https://github.com/rshade/finfocus-plugin-azure-public/issues/35)) ([a7cf0ee](https://github.com/rshade/finfocus-plugin-azure-public/commit/a7cf0ee55276254d9ba1f975adf4cd135da3f7f3)), closes [#19](https://github.com/rshade/finfocus-plugin-azure-public/issues/19)
* **logging:** implement zerolog structured logging with trace ID propagation ([#24](https://github.com/rshade/finfocus-plugin-azure-public/issues/24)) ([f38864b](https://github.com/rshade/finfocus-plugin-azure-public/commit/f38864bbe5c42343c5a5f76dbc291c1d5f597b2c)), closes [#6](https://github.com/rshade/finfocus-plugin-azure-public/issues/6)
* **manifest:** list supported Azure resource types in the plugin manifest ([15dfeca](https://github.com/rshade/finfocus-plugin-azure-public/commit/15dfeca9410f3af5cacca626f343eb118c1e5767)), closes [#44](https://github.com/rshade/finfocus-plugin-azure-public/issues/44)
* **plugin:** advertise only the azure provider ([b48531a](https://github.com/rshade/finfocus-plugin-azure-public/commit/b48531a06804ec07b75793f8e5752a000bf8e170)), closes [#84](https://github.com/rshade/finfocus-plugin-azure-public/issues/84)
* **pricing:** accept azure-native type tokens (AZ-6.15) ([8669e06](https://github.com/rshade/finfocus-plugin-azure-public/commit/8669e06ae4f5648a32920fc08f3ea9639b7f37fc))
* **pricing:** accept Spot and storage capacity aliases ([787881e](https://github.com/rshade/finfocus-plugin-azure-public/commit/787881ec945bbdefc97a2afa431b3a9eb68ef283)), closes [#42](https://github.com/rshade/finfocus-plugin-azure-public/issues/42) [#50](https://github.com/rshade/finfocus-plugin-azure-public/issues/50)
* **pricing:** add ResourceDescriptor to Azure PriceQuery mapper ([#37](https://github.com/rshade/finfocus-plugin-azure-public/issues/37)) ([f546985](https://github.com/rshade/finfocus-plugin-azure-public/commit/f54698547cb053c60b982520b45cbd6c88981355)), closes [#16](https://github.com/rshade/finfocus-plugin-azure-public/issues/16)
* **pricing:** advertise real capabilities and serve plugin inspect ([1d7cdda](https://github.com/rshade/finfocus-plugin-azure-public/commit/1d7cdda2e8a825881a92e550c4f3219c3d79d7c5)), closes [#44](https://github.com/rshade/finfocus-plugin-azure-public/issues/44)
* **pricing:** align the actual-cost FOCUS record with FOCUS 1.3 ([4fc287c](https://github.com/rshade/finfocus-plugin-azure-public/commit/4fc287c8382b042c0e3e1eb6c14e32e432834e43)), closes [#46](https://github.com/rshade/finfocus-plugin-azure-public/issues/46)
* **pricing:** attach a FOCUS record when an account id is set (AZ-6.5) ([d2a5b17](https://github.com/rshade/finfocus-plugin-azure-public/commit/d2a5b17c4d42a5a2bb35763e6486e9ba470a7214))
* **pricing:** implement CostSourceService method stubs ([#25](https://github.com/rshade/finfocus-plugin-azure-public/issues/25)) ([31b88c9](https://github.com/rshade/finfocus-plugin-azure-public/commit/31b88c9a8cff8567c3f859337e9d656d8dbbabb2)), closes [#5](https://github.com/rshade/finfocus-plugin-azure-public/issues/5)
* **pricing:** implement EstimateCost RPC for VM pricing ([#58](https://github.com/rshade/finfocus-plugin-azure-public/issues/58)) ([7a6347f](https://github.com/rshade/finfocus-plugin-azure-public/commit/7a6347f7840bacef207fd51191e95ea2431ba34a))
* **pricing:** implement EstimateCost RPC for VM pricing ([#58](https://github.com/rshade/finfocus-plugin-azure-public/issues/58)) ([#62](https://github.com/rshade/finfocus-plugin-azure-public/issues/62)) ([c7a1f4f](https://github.com/rshade/finfocus-plugin-azure-public/commit/c7a1f4fb587127bad768bc9522d7615d14ed6a8c)), closes [#18](https://github.com/rshade/finfocus-plugin-azure-public/issues/18)
* **pricing:** parse savings plan rates and reservation term totals (AZ-6.3) ([e3040ef](https://github.com/rshade/finfocus-plugin-azure-public/commit/e3040ef62b179604668e95a5d4746ef5012a6ff3))
* **pricing:** price every mapped type from EstimateCost (AZ-6.7) ([7f75229](https://github.com/rshade/finfocus-plugin-azure-public/commit/7f752294dbb81798d15e018bce60716d78b4af91))
* **pricing:** price GetActualCost from the request descriptor ([d5ec8ea](https://github.com/rshade/finfocus-plugin-azure-public/commit/d5ec8ea6fed77530d6097c188f602548998bce74)), closes [#93](https://github.com/rshade/finfocus-plugin-azure-public/issues/93)
* **pricing:** price Standard Load Balancer rules (AZ-6.9) ([e8aca80](https://github.com/rshade/finfocus-plugin-azure-public/commit/e8aca80e03bdb12d87779b13196d8273aa30893b))
* **pricing:** quote Pulumi virtual machines ([7a9124c](https://github.com/rshade/finfocus-plugin-azure-public/commit/7a9124c90ad932eed8125d738288f487e70ffc4a))
* **pricing:** quote Pulumi virtual machines and scale sets ([a28c4ea](https://github.com/rshade/finfocus-plugin-azure-public/commit/a28c4ea7945c008e5b16b20d9ab7f862a8a24b3a))
* **pricing:** read per-type Pulumi SKU properties ([923cf75](https://github.com/rshade/finfocus-plugin-azure-public/commit/923cf7506809de9fac5cafd9d206d8e40e683b02)), closes [#69](https://github.com/rshade/finfocus-plugin-azure-public/issues/69)
* **pricing:** read Pulumi inputs from descriptor attributes ([d508847](https://github.com/rshade/finfocus-plugin-azure-public/commit/d50884761d99bfba53cceee8e4503368980d5a74)), closes [#90](https://github.com/rshade/finfocus-plugin-azure-public/issues/90)
* **pricing:** return VM price options and region prices ([dd67633](https://github.com/rshade/finfocus-plugin-azure-public/commit/dd676331338f658e8d9886295993cba37667034d)), closes [#45](https://github.com/rshade/finfocus-plugin-azure-public/issues/45) [#47](https://github.com/rshade/finfocus-plugin-azure-public/issues/47)


### Bug Fixes

* **cache:** cache empty price pages and read VM references live ([3e99008](https://github.com/rshade/finfocus-plugin-azure-public/commit/3e99008f1428ccf9e22f2ab71de8d66058534454)), closes [#75](https://github.com/rshade/finfocus-plugin-azure-public/issues/75)
* **cache:** reject bodies that are not price pages and expire empty pages sooner ([cc9dd1e](https://github.com/rshade/finfocus-plugin-azure-public/commit/cc9dd1e39c016aacb5fa94cb3b016f70a14068e4)), closes [#75](https://github.com/rshade/finfocus-plugin-azure-public/issues/75)
* **ci:** lint workflow files and fall back the release token ([b040e17](https://github.com/rshade/finfocus-plugin-azure-public/commit/b040e176268f7d68bdd992a42a05f4dcd1c6404b))
* **pricing:** bill storage bands and optional cosmos size (AZ-6.14) ([28596d8](https://github.com/rshade/finfocus-plugin-azure-public/commit/28596d8e166cae42bcde01d74cb93697d595d75d))
* **pricing:** bill zone-redundant SQL storage at the zone rate ([3f1ddb4](https://github.com/rshade/finfocus-plugin-azure-public/commit/3f1ddb4d2020807add5be3a8883a6205e7ac07e5)), closes [#77](https://github.com/rshade/finfocus-plugin-azure-public/issues/77)
* **pricing:** count FOCUS quantities and map services like Azure ([83ee980](https://github.com/rshade/finfocus-plugin-azure-public/commit/83ee9800805b0f57e0423749bc1155d6ad269b8c)), closes [#46](https://github.com/rshade/finfocus-plugin-azure-public/issues/46)
* **pricing:** drop unknown attribute values and bound the merged tags ([93a16d5](https://github.com/rshade/finfocus-plugin-azure-public/commit/93a16d565d036b8c23c09a7e18ee1f2e7c781f0e)), closes [#90](https://github.com/rshade/finfocus-plugin-azure-public/issues/90)
* **pricing:** enforce descriptor limits and tighten actual-cost tests ([7a07d7b](https://github.com/rshade/finfocus-plugin-azure-public/commit/7a07d7bdbb669918d5617bae0cde8ebbeb237b95)), closes [#93](https://github.com/rshade/finfocus-plugin-azure-public/issues/93)
* **pricing:** fall back to the legacy blob product where GPv2 lacks a sku ([27606f7](https://github.com/rshade/finfocus-plugin-azure-public/commit/27606f7c74a20698acec9f122cb3d62d9b8a9c48)), closes [#79](https://github.com/rshade/finfocus-plugin-azure-public/issues/79)
* **pricing:** honour Spot priority on EstimateCost (AZ-6.2) ([45edfdd](https://github.com/rshade/finfocus-plugin-azure-public/commit/45edfdd6a340f15a5e799cb6fccdf2c64392050f))
* **pricing:** keep pricing spec rates core would multiply exact ([d3dd153](https://github.com/rshade/finfocus-plugin-azure-public/commit/d3dd15348cdc6e9c0dfe7034ad97ea9229217825)), closes [#44](https://github.com/rshade/finfocus-plugin-azure-public/issues/44)
* **pricing:** note the request-unit product has no storage meter (AZ-6.8) ([0fcaba2](https://github.com/rshade/finfocus-plugin-azure-public/commit/0fcaba2daada4232c95b25bbc1e3db5372d8e6dd))
* **pricing:** price blob storage from General Block Blob v2 ([73b754c](https://github.com/rshade/finfocus-plugin-azure-public/commit/73b754ca4a8abe9c9d78ac7c0a2513a8a6101125)), closes [#79](https://github.com/rshade/finfocus-plugin-azure-public/issues/79)
* **pricing:** price the AKS Free control plane at zero ([d775704](https://github.com/rshade/finfocus-plugin-azure-public/commit/d7757048e7a62da1afc98cffb2a92fa9165507f0)), closes [#49](https://github.com/rshade/finfocus-plugin-azure-public/issues/49)
* **pricing:** refuse unpriceable Pulumi SKU inputs and bill disk tiers ([bf4e885](https://github.com/rshade/finfocus-plugin-azure-public/commit/bf4e8857f1e3e5c0afede225f500b24d0cf0eec5)), closes [#69](https://github.com/rshade/finfocus-plugin-azure-public/issues/69)
* **pricing:** send Web services as Other with FOCUS columns ([8a36a26](https://github.com/rshade/finfocus-plugin-azure-public/commit/8a36a269c9a50ba3d19286e7fe7ada527d846f29)), closes [#46](https://github.com/rshade/finfocus-plugin-azure-public/issues/46)
* **pricing:** stop a Windows token using the Linux meter (AZ-6.13) ([24444a4](https://github.com/rshade/finfocus-plugin-azure-public/commit/24444a4ebe9a25bae8feeb79b62ff5b9cd941471))


### Documentation

* amend constitution to v1.1.0 (docstring coverage threshold) ([#29](https://github.com/rshade/finfocus-plugin-azure-public/issues/29)) ([937003e](https://github.com/rshade/finfocus-plugin-azure-public/commit/937003e142aadad1436a4565fe9d47b61fff07fb))
* create constitution v1.0.0 (quality, testing, UX, documentation, performance) ([82e1201](https://github.com/rshade/finfocus-plugin-azure-public/commit/82e12018f4be4f582bc60c616bb74098abb00968))
* describe provider as the cloud and azure-native as a package ([620e2fa](https://github.com/rshade/finfocus-plugin-azure-public/commit/620e2fa400e726b85ad4c9be7f9aca64ee4a6add)), closes [#84](https://github.com/rshade/finfocus-plugin-azure-public/issues/84)
* mark 43, 48, and 49 done in the roadmap summary ([a383e67](https://github.com/rshade/finfocus-plugin-azure-public/commit/a383e67e4ade02f9a7fdb0d22cb3323f2a32ee88))
* match the guides to the priced types (AZ-6.11) ([ce03a65](https://github.com/rshade/finfocus-plugin-azure-public/commit/ce03a658c3ebde1723824dff12b0548fee8fd892))
* note that actual cost lacks resource inputs in the readme ([7fc8317](https://github.com/rshade/finfocus-plugin-azure-public/commit/7fc8317449647ba532952b827be4a604e1475490)), closes [#90](https://github.com/rshade/finfocus-plugin-azure-public/issues/90)
* **pricing:** link the spec issues for extra prices (AZ-6.4) ([80a96be](https://github.com/rshade/finfocus-plugin-azure-public/commit/80a96beb4f2e49eddea1182ca96e4c166072c1d7))
* record the delivered pricing issues ([eadffe3](https://github.com/rshade/finfocus-plugin-azure-public/commit/eadffe3222953a662910f7e541f8ffb31f5b936d)), closes [#51](https://github.com/rshade/finfocus-plugin-azure-public/issues/51) [#56](https://github.com/rshade/finfocus-plugin-azure-public/issues/56) [#57](https://github.com/rshade/finfocus-plugin-azure-public/issues/57) [#59](https://github.com/rshade/finfocus-plugin-azure-public/issues/59) [#60](https://github.com/rshade/finfocus-plugin-azure-public/issues/60)
* revert the hand-written changelog note ([d057ce4](https://github.com/rshade/finfocus-plugin-azure-public/commit/d057ce49dcc4e61bbe78617a04195696eb7ffa74))
* say actual cost receives no resource inputs ([4be801f](https://github.com/rshade/finfocus-plugin-azure-public/commit/4be801f00d068586dc68afaf4536efc611dfa8c2)), closes [#90](https://github.com/rshade/finfocus-plugin-azure-public/issues/90)
* write the superpowers run report (AZ-6.13) ([fc55406](https://github.com/rshade/finfocus-plugin-azure-public/commit/fc554067896d90eef48bdaa9b2e950d82d8f17a3))

## [0.1.0] - 2026-10-01

### Added

- Virtual Machines, with Spot selected by the priority tag
- Managed Disks
- Blob Storage
- Storage Accounts
- App Service plans
- Function Apps
- AKS control plane
- SQL Database, GP Gen5 provisioned
- Cosmos DB accounts
- `GetProjectedCost`, `GetActualCost`, `DryRun`, and `GetPricingSpec`

### Fixed

- Managed Disk and Blob Storage queries use the Retail Prices `productName` and `skuName`. The live disk meter is `{tier} {LRS|ZRS} Disk` on service `Storage`. Blob capacity uses the `Blob Storage` base tier.
- `GetPluginInfo` reports spec version `v0.7.0`. `EstimateCost` selects the on-demand Linux VM meter. Blob Storage returns not found when no `Data Stored` meter matches.
- Blob Storage and Storage Accounts bill capacity across volume bands. A size past the first `tierMinimumUnits` uses the next band's rate for the remainder.
- Cosmos DB provisioned quotes omit storage when `size_gb` is absent. The scale pricing model does the same.
- `EstimateCost` honours Virtual Machine `priority=Spot` and returns pricing category Dynamic. The interruption score stays 0 because no risk source is available.
- The Retail Prices client keeps a preview `savingsPlan` array on a Consumption meter. `ReservationHourly` treats a Reservation `retailPrice` as the term total (8,760 hours for one year, 26,280 for three). No RPC returns those extra prices. The spec proposals are issues 588 and 589.
- `GetActualCost` attaches a FOCUS record when `FINFOCUS_BILLING_ACCOUNT_ID` is set. An empty setting leaves the record unset and still returns the scaled retail cost. The request has no billing-account field (spec issue 590).
- `EstimateCost` prices every mapped resource type. Virtual machines and managed disks keep their attribute parsers. The other types use the same quote as `GetProjectedCost`.
- Cosmos DB request-unit quotes say that product publishes no storage meter. A live query on 2026-10-01 returned only the `1M RUs` meter. The AKS Free control-plane meter is 0.05 USD per hour, effective 2026-10-01, which is 36.50 per month.
- Standard Load Balancer quotes bill the included rules meter. A regional page with no rows is read again at price region `Global`. Omitted `rule_count` uses that meter once and covers up to 5 rules. A higher `rule_count` adds the overage meter. `data_processed_gb` is charged only when set. Gateway and cross-region meters are not quoted.
- Providers `azure` and `azure-native` are accepted, including the classic and native type tokens for the ten priced types. An `azure-native:web:WebApp` resource is priced as a function app only when `kind` is `FunctionApp`.
- `azure:compute/windowsVirtualMachine:WindowsVirtualMachine` is not quoted. That token no longer returns the Linux meter. `EstimateCost` and the FOCUS record accept `azure-native:web:WebApp` when `kind` is `FunctionApp`. A managed disk pricing spec uses `per_month` for the tier price.
- Guides describe `GetActualCost` as the public retail month times hours over 730. It is a running-cost estimate. It does not read billed spend.
