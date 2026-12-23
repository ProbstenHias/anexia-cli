# Changelog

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
