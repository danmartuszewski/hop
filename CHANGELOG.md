# Changelog

## [1.9.3](https://github.com/danmartuszewski/hop/compare/v1.9.2...v1.9.3) (2026-12-29)


### Performance Improvements

* Accelerated connection searches and target resolution ([75c5487](https://github.com/danmartuszewski/hop/commit/75c548755e8bb6a665782dd7d546d0ea2daa41b5))
* Kept the dashboard responsive with large connection lists ([4ce3228](https://github.com/danmartuszewski/hop/commit/4ce3228b6d2c0c037b5fade052246c2ef5370196))
* Reduced configuration and history overhead for MCP requests ([0f9540f](https://github.com/danmartuszewski/hop/commit/0f9540f20457f502ab5e66774bf5af59abf67413))
* Reduced SSH scheduling and terminal output overhead ([aa34920](https://github.com/danmartuszewski/hop/commit/aa3492076747bbb07efc8ee773957bf13b968985))

## [1.9.2](https://github.com/danmartuszewski/hop/compare/v1.9.1...v1.9.2) (2026-10-12)


### Bug Fixes

* Corrected config persistence and bounded execution output ([3514045](https://github.com/danmartuszewski/hop/commit/3514045d3c0c4494ff6492fff8d8f9730534ccfa))
* Corrected SSH config directive separators ([c3dadec](https://github.com/danmartuszewski/hop/commit/c3dadec0ed52cdee0e3a3d3e5dac162da558100c))
* Made config and history saves atomic ([f49e945](https://github.com/danmartuszewski/hop/commit/f49e9458fbf51e85a61a148d547f9db98a59f0d6))

## [1.9.1](https://github.com/danmartuszewski/hop/compare/v1.9.0...v1.9.1) (2026-06-22)


### Bug Fixes

* prevent ssh argument injection via crafted host ([5578cc3](https://github.com/danmartuszewski/hop/commit/5578cc31bfd3ed4e617baf1b2dc36432277bf1f1))

With thanks to [@obeone](https://github.com/obeone) for the responsible disclosure of the SSH argument injection issue. 🙏

## [1.9.0](https://github.com/danmartuszewski/hop/compare/v1.8.0...v1.9.0) (2026-06-15)


### Features

* add per-connection landing directory ([4e9e106](https://github.com/danmartuszewski/hop/commit/4e9e1061b7decfe0015967c2b889aa46eaa5d59e))
* prefill duplicate connection with smart copy id ([5736043](https://github.com/danmartuszewski/hop/commit/5736043d0693011463243929b06c5b48171ccb88))


### Bug Fixes

* use net.JoinHostPort for IPv6-safe health check address ([143ed6c](https://github.com/danmartuszewski/hop/commit/143ed6c15bae9afc101227f9679bdbdd71a64c88))

## [1.8.0](https://github.com/danmartuszewski/hop/compare/v1.7.0...v1.8.0) (2026-06-02)


### Features

* add identity file field to connection form ([#24](https://github.com/danmartuszewski/hop/issues/24)) ([26ad531](https://github.com/danmartuszewski/hop/commit/26ad531bdbaaf1c92581a7af2a3f0a73ae9039f3))

## [1.7.0](https://github.com/danmartuszewski/hop/compare/v1.6.0...v1.7.0) (2026-05-05)


### Features

* **tui:** add bundled theme presets with live picker ([fc41c39](https://github.com/danmartuszewski/hop/commit/fc41c39341a2bfbaf9c76a19676587fd0eddfdfa))
* **tui:** group dashboard footer shortcuts onto two lines ([754985f](https://github.com/danmartuszewski/hop/commit/754985f21e34ff349d8e5de7184f634184d71b98))

## [1.6.0](https://github.com/danmartuszewski/hop/compare/v1.5.0...v1.6.0) (2026-05-05)


### Features

* **tui:** Add configurable theme and custom color palette support ([#20](https://github.com/danmartuszewski/hop/issues/20)) ([67046e1](https://github.com/danmartuszewski/hop/commit/67046e1014bc1d8fc56897aba141eb3678b33bb7))


### Bug Fixes

* **tui:** restore warning color in import view ([7e1324e](https://github.com/danmartuszewski/hop/commit/7e1324edb58df4620dfb6da24bfc2ac2b3d36720))

## [1.5.0](https://github.com/danmartuszewski/hop/compare/v1.4.0...v1.5.0) (2026-04-19)


### Features

* add `hop get` command for scripting ([245b0be](https://github.com/danmartuszewski/hop/commit/245b0be91de0ab5f2d09b5a116522c3b7013a477))

## [1.4.0](https://github.com/danmartuszewski/hop/compare/v1.3.0...v1.4.0) (2026-04-19)


### Features

* add cmux terminal support for hop open ([6067d99](https://github.com/danmartuszewski/hop/commit/6067d995636999e1da20d267a4df80abb32fd9a7))
* add Ghostty terminal support for hop open ([97cff53](https://github.com/danmartuszewski/hop/commit/97cff5351a6ce293113ed3f65aa611399bf1a3ab)), closes [#17](https://github.com/danmartuszewski/hop/issues/17)
* add WezTerm, Tilix, and Terminator terminal support ([f1cf7cd](https://github.com/danmartuszewski/hop/commit/f1cf7cd1cd2bfb69fa7dc78c465eae00e1d18ac5))


### Bug Fixes

* remove redundant status message on health check refresh ([90e685b](https://github.com/danmartuszewski/hop/commit/90e685bfcc88ca2d52ffd503257a2903afe284d1))

## [1.3.0](https://github.com/danmartuszewski/hop/compare/v1.2.0...v1.3.0) (2026-03-08)


### Features

* add connection health indicators to dashboard ([17664e9](https://github.com/danmartuszewski/hop/commit/17664e97cfc7533f99b15aa5f8adca2d0f9d4e90))

## [1.2.0](https://github.com/danmartuszewski/hop/compare/v1.1.1...v1.2.0) (2026-03-08)


### Features

* add mosh support as alternative to SSH ([e7bc593](https://github.com/danmartuszewski/hop/commit/e7bc5930550597e927faf3228ff694c710d7de47)), closes [#13](https://github.com/danmartuszewski/hop/issues/13)

## [1.1.1](https://github.com/danmartuszewski/hop/compare/v1.1.0...v1.1.1) (2026-02-17)


### Bug Fixes

* shorten server.json description to fit 100 char limit ([132d830](https://github.com/danmartuszewski/hop/commit/132d8302425977440868bc045d2488a04c4ebc09))

## [1.1.0](https://github.com/danmartuszewski/hop/compare/v1.0.1...v1.1.0) (2026-02-17)


### Features

* add MCP server for AI assistant integration ([93f7684](https://github.com/danmartuszewski/hop/commit/93f768455f5ae1b616c929812529680a6f6aa390))

## [1.0.1](https://github.com/danmartuszewski/hop/compare/v1.0.0...v1.0.1) (2026-02-16)


### Bug Fixes

* use PAT in release-please to trigger release workflow ([1b7a31e](https://github.com/danmartuszewski/hop/commit/1b7a31ea7116227cba03c59e5166a3169a0687aa))

## 1.0.0 (2026-02-15)


### Features

* add connection details panel to dashboard ([ce39d66](https://github.com/danmartuszewski/hop/commit/ce39d669db034ed16401b9964b04c122dce31e41))
* add context-aware SSH error suggestions ([21c972a](https://github.com/danmartuszewski/hop/commit/21c972a393d367a05e9901da152e085afd54c6a9))
* add export connections to YAML ([#4](https://github.com/danmartuszewski/hop/issues/4)) ([baa6428](https://github.com/danmartuszewski/hop/commit/baa642802956b0f7f200c96c447fe0103acd16f9))
* add GoReleaser and Homebrew tap distribution ([f76fc39](https://github.com/danmartuszewski/hop/commit/f76fc3961e441c518e8e9b0c4b185a24fd6433cd))
* add hop CLI tool for SSH connection management ([f2c5f71](https://github.com/danmartuszewski/hop/commit/f2c5f7179b92fc9c447f256db81bf664c56471dc))
* add mouse support to dashboard ([6ec0254](https://github.com/danmartuszewski/hop/commit/6ec0254382eb9744f8ad70046e930aa3ba7c53ed))
* add recent connections tracking ([c94b495](https://github.com/danmartuszewski/hop/commit/c94b495e4393d2d2ecfc0b185667476708b54572))
* add shell completion support ([9ffd7e4](https://github.com/danmartuszewski/hop/commit/9ffd7e4fcb5dd47da5746e88a03766598e909849))
* add SSH config import with ProxyJump and ForwardAgent support ([305530c](https://github.com/danmartuszewski/hop/commit/305530ce5f8e972ca40996bedab8cbbcbdf63aad))
* add tag filter UI to dashboard ([9bf9ad0](https://github.com/danmartuszewski/hop/commit/9bf9ad057a1bb0475ddadcdbd308968a713d2aa2))
* implement multi-exec command for parallel SSH execution ([a920226](https://github.com/danmartuszewski/hop/commit/a9202262f4546d4aa5bbfeeaa48927247dff0575))
* implement terminal detection for multi-open feature ([52d61c6](https://github.com/danmartuszewski/hop/commit/52d61c655559dbbe2d224375e5961fde8402b135))
* return to dashboard after SSH session ends ([b4680d2](https://github.com/danmartuszewski/hop/commit/b4680d26b7a20271814e755cf3409145b9399b84)), closes [#7](https://github.com/danmartuszewski/hop/issues/7)
* support multi-keyword filter with AND logic ([2d9b26a](https://github.com/danmartuszewski/hop/commit/2d9b26adbf4626ae346fa403d7cfd2b460295371))
* use fuzzy matching with scoring in dashboard filter ([7091968](https://github.com/danmartuszewski/hop/commit/709196809d1ace9c331fc13d24917865fec112a4))


### Bug Fixes

* improve connection form UX ([5de409d](https://github.com/danmartuszewski/hop/commit/5de409d7c3be898b0c78dfd5dfaba95f35e10f62))
* improve port display in connection list ([8a75aad](https://github.com/danmartuszewski/hop/commit/8a75aad99d815b9c913b1225c82515fac16fe758))
* prevent config save from adding empty values for omitted keys ([4d05fda](https://github.com/danmartuszewski/hop/commit/4d05fdae25b0521c162e6b5ed1c184c1d4f22d2b))
* remove truncated placeholders from edit form fields ([ad063f6](https://github.com/danmartuszewski/hop/commit/ad063f6d39a5d7de3b35abd6bf1d62c31c976a4d))
* **tui:** align mouse click hit-testing with rendered rows ([a554022](https://github.com/danmartuszewski/hop/commit/a5540226f39afaaa77f45926bad999ad16ac5df0))
