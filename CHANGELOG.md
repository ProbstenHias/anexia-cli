# Changelog

## [0.12.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.11.0...v0.12.0) (2026-12-30)


### Features

* **k8s:** add cluster settings, upgrades and node pool management ([#41](https://github.com/ProbstenHias/anexia-cli/issues/41)) ([e0efaba](https://github.com/ProbstenHias/anexia-cli/commit/e0efaba109ee5337540cb0b4697fa6f41e4d7a5a))
* **lb:** add load balancer commands ([#42](https://github.com/ProbstenHias/anexia-cli/issues/42)) ([7419c07](https://github.com/ProbstenHias/anexia-cli/commit/7419c07747c0a14a1331ffd951885f26df131c19))


### Bug Fixes

* show Engine error reasons ([#96](https://github.com/ProbstenHias/anexia-cli/issues/96)) ([3dea968](https://github.com/ProbstenHias/anexia-cli/commit/3dea96810a87d4400062931218030da5d1edc457))

## [0.11.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.10.0...v0.11.0) (2026-12-25)


### Features

* add --debug, rate limit retries and a user agent ([#86](https://github.com/ProbstenHias/anexia-cli/issues/86)) ([a3aedde](https://github.com/ProbstenHias/anexia-cli/commit/a3aeddeec5012ce20b653e465ef3590220f072db))
* add a default location for create commands ([#91](https://github.com/ProbstenHias/anexia-cli/issues/91)) ([f3fd32c](https://github.com/ProbstenHias/anexia-cli/commit/f3fd32cf9fa819f842c0bed4c6045d9417907132)), refs [#72](https://github.com/ProbstenHias/anexia-cli/issues/72)
* add accounts, whoami and logout ([#89](https://github.com/ProbstenHias/anexia-cli/issues/89)) ([48ca987](https://github.com/ProbstenHias/anexia-cli/commit/48ca98753e59de4f78a478bac2ad798b04205f0c)), refs [#64](https://github.com/ProbstenHias/anexia-cli/issues/64) [#71](https://github.com/ProbstenHias/anexia-cli/issues/71)
* add the api command for raw Engine requests ([#87](https://github.com/ProbstenHias/anexia-cli/issues/87)) ([022cbe2](https://github.com/ProbstenHias/anexia-cli/commit/022cbe288e4dbf1683d73c80bd9b2ad422cbde56))
* attest release artifacts ([#85](https://github.com/ProbstenHias/anexia-cli/issues/85)) ([a53b4bd](https://github.com/ProbstenHias/anexia-cli/commit/a53b4bda86ea91684033e62ce0e1f0bd3f34a1d9))
* complete resource names and flag values in the shell ([#92](https://github.com/ProbstenHias/anexia-cli/issues/92)) ([85a3051](https://github.com/ProbstenHias/anexia-cli/commit/85a3051a2112ff24be526395965729f9ea62f8ab))
* **output:** add --query and --columns ([#82](https://github.com/ProbstenHias/anexia-cli/issues/82)) ([ad96146](https://github.com/ProbstenHias/anexia-cli/commit/ad961469722902d02a3fcd1fe111cf9b7c208cfc))
* ship man pages and shell completions ([#83](https://github.com/ProbstenHias/anexia-cli/issues/83)) ([94c0484](https://github.com/ProbstenHias/anexia-cli/commit/94c0484e415138922540d017337dd2851a28e039))
* store API tokens in the system keychain ([#93](https://github.com/ProbstenHias/anexia-cli/issues/93)) ([d62dd11](https://github.com/ProbstenHias/anexia-cli/commit/d62dd11aaa9f1c6c3e7fcf2471de5260b38107b6))
* **vm:** filter the vm list by location ([#81](https://github.com/ProbstenHias/anexia-cli/issues/81)) ([5865365](https://github.com/ProbstenHias/anexia-cli/commit/58653654238013db80b022b13b5a9eca0196f244))

## [0.10.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.9.0...v0.10.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* **cli:** organize commands by task and add login ([#37](https://github.com/ProbstenHias/anexia-cli/issues/37))

### Features

* add function and api gateway commands ([#44](https://github.com/ProbstenHias/anexia-cli/issues/44)) ([418cd00](https://github.com/ProbstenHias/anexia-cli/commit/418cd0049114050406df5cfcb0f7c2ea9bc532ca))
* add scoop and linux packages ([#62](https://github.com/ProbstenHias/anexia-cli/issues/62)) ([83c156f](https://github.com/ProbstenHias/anexia-cli/commit/83c156ff690b596523b7c705f3b9c721df4903cf))
* add user and permission group commands and rework inventory ([#45](https://github.com/ProbstenHias/anexia-cli/issues/45)) ([f6ab2c3](https://github.com/ProbstenHias/anexia-cli/commit/f6ab2c3200db8691484a63ae5aaf8eae75edf8e4))
* **cli:** organize commands by task and add login ([#37](https://github.com/ProbstenHias/anexia-cli/issues/37)) ([3036575](https://github.com/ProbstenHias/anexia-cli/commit/3036575ad6b635b1dd557ba9b30bbcc2acc58b1a))
* **dns:** address zones and records by name ([#40](https://github.com/ProbstenHias/anexia-cli/issues/40)) ([66ea649](https://github.com/ProbstenHias/anexia-cli/commit/66ea64974c6073e6e2a54dcaa704c7b129a82e25))
* **network:** rework prefix and address commands ([#39](https://github.com/ProbstenHias/anexia-cli/issues/39)) ([6b066a0](https://github.com/ProbstenHias/anexia-cli/commit/6b066a001da7b5fccbf8dc1d4fe543352faf4c14))
* **storage:** add object storage commands ([#47](https://github.com/ProbstenHias/anexia-cli/issues/47)) ([de3e99f](https://github.com/ProbstenHias/anexia-cli/commit/de3e99f7bcce51b20e52e54601ba53878329bda6))
* support go install ([#65](https://github.com/ProbstenHias/anexia-cli/issues/65)) ([5a9abdd](https://github.com/ProbstenHias/anexia-cli/commit/5a9abddb1343128ab78ae2bd9e5cddd9ed77fe92))
* **vm:** manage the full virtual machine lifecycle ([#38](https://github.com/ProbstenHias/anexia-cli/issues/38)) ([ecd840a](https://github.com/ProbstenHias/anexia-cli/commit/ecd840a958d903c0747898c40d0593d21965c37e))


### Bug Fixes

* replace deprecated homebrew cask settings ([#63](https://github.com/ProbstenHias/anexia-cli/issues/63)) ([ecb0aef](https://github.com/ProbstenHias/anexia-cli/commit/ecb0aef056e8796976273ce464364d8885e67ba8))

## [0.9.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.8.0...v0.9.0) (2026-12-23)


### Features

* **vsphere:** add vm list and vm delete ([#35](https://github.com/ProbstenHias/anexia-cli/issues/35)) ([3ca5ad0](https://github.com/ProbstenHias/anexia-cli/commit/3ca5ad0d01d4a70d5ba03f6c2e7a30642a972a03))

## [0.8.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.7.0...v0.8.0) (2026-12-23)


### Features

* **kubernetes:** add cluster update to change the version ([#33](https://github.com/ProbstenHias/anexia-cli/issues/33)) ([984c632](https://github.com/ProbstenHias/anexia-cli/commit/984c632b2fb5eb24c19ae1688f45b79464e1cd86))
* **vsphere:** add availability-zone list with CPU and disk categories ([#27](https://github.com/ProbstenHias/anexia-cli/issues/27)) ([5a1755d](https://github.com/ProbstenHias/anexia-cli/commit/5a1755dddbdc37e11dd835550620a50ae5529786))


### Bug Fixes

* **kubernetes:** make cluster update start the upgrade ([#34](https://github.com/ProbstenHias/anexia-cli/issues/34)) ([207e479](https://github.com/ProbstenHias/anexia-cli/commit/207e479c15335dba612d532047e311ddc8f32580))

## [0.7.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.6.0...v0.7.0) (2026-10-27)


### Features

* **vsphere:** add location, template and disk-type commands ([#19](https://github.com/ProbstenHias/anexia-cli/issues/19)) ([ea281ef](https://github.com/ProbstenHias/anexia-cli/commit/ea281effe810e59c8b53c4470ad3e28eb9e3dc5c))


### Bug Fixes

* **dns:** accept quoted TXT data on record create and update ([#24](https://github.com/ProbstenHias/anexia-cli/issues/24)) ([c69ebeb](https://github.com/ProbstenHias/anexia-cli/commit/c69ebebe5b15f666640448446da42c438dbd5647))
* **dns:** reject trailing content after a zone apply changeset ([#25](https://github.com/ProbstenHias/anexia-cli/issues/25)) ([739c7f8](https://github.com/ProbstenHias/anexia-cli/commit/739c7f882f5d0ff5dfa8c90c96ecff72325fea0b))

## [0.6.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.5.0...v0.6.0) (2026-09-12)


### Features

* **kubernetes:** add cluster, node-pool and kubeconfig commands ([#16](https://github.com/ProbstenHias/anexia-cli/issues/16)) ([cf3599f](https://github.com/ProbstenHias/anexia-cli/commit/cf3599fabc87281e49c2e8857702a6ed118962f6))
* **network:** add address create, update, delete and reserve verbs ([#18](https://github.com/ProbstenHias/anexia-cli/issues/18)) ([f485636](https://github.com/ProbstenHias/anexia-cli/commit/f485636c2880b752d6f7e568f5c5d53210ff5a95))

## [0.5.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.4.0...v0.5.0) (2026-09-05)


### Features

* **network:** add prefix create, update and delete ([#14](https://github.com/ProbstenHias/anexia-cli/issues/14)) ([07d0d3b](https://github.com/ProbstenHias/anexia-cli/commit/07d0d3b37c39e503c47f5cdf894acfda4075fa16))

## [0.4.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.3.0...v0.4.0) (2026-09-04)


### Features

* **network:** add vlan create, update and delete ([#12](https://github.com/ProbstenHias/anexia-cli/issues/12)) ([0c37594](https://github.com/ProbstenHias/anexia-cli/commit/0c37594f4b279836f0fb795ba13d438f17fe7e2a))

## [0.3.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.2.0...v0.3.0) (2026-08-25)


### Features

* **dns:** add the dns group with zones and records ([#11](https://github.com/ProbstenHias/anexia-cli/issues/11)) ([4a8031f](https://github.com/ProbstenHias/anexia-cli/commit/4a8031f6919b88259fc2b10eec18dbb2fe6218f2))
* **network:** add network group with vlan, prefix, and address ([#9](https://github.com/ProbstenHias/anexia-cli/issues/9)) ([bf0770d](https://github.com/ProbstenHias/anexia-cli/commit/bf0770d690db1768587409a53cee8d7732249d60))

## [0.2.0](https://github.com/ProbstenHias/anexia-cli/compare/v0.1.0...v0.2.0) (2026-08-24)


### ⚠ BREAKING CHANGES

* establish a consistent resource-oriented CLI ([#7](https://github.com/ProbstenHias/anexia-cli/issues/7))

### Features

* establish a consistent resource-oriented CLI ([#7](https://github.com/ProbstenHias/anexia-cli/issues/7)) ([77c354f](https://github.com/ProbstenHias/anexia-cli/commit/77c354fee304950681a512d55af86b9ebdf26f54))

## 0.1.0 (2026-08-21)


### Features

* add anexia CLI with vsphere location listing ([6858c7a](https://github.com/ProbstenHias/anexia-cli/commit/6858c7a5a65832e8f06174342cdabe70553c40c5))
