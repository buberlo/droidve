# Catalogue evidence inventory

**Release on hold.** REDMAGIC Astra NP05J, Android 16, ARM64. Mixed development builds.
See [observations and limitations](v1-current.md#catalogue). All rows await a frozen candidate run.
Hashes identify private files only. Suggested Mac takes may cover multiple services and require editorial review.
Keep raw logs and recordings private. Log names are relative to .droidve-work/v1 and clips to DroidVE-Trailer.

| Application | Development logs | Suggested take |
| --- | --- | --- |
| Debian | linux107.log | Mac/20261231-191558-Linux.webm |
| Alpine | linux107.log, points100.log | Mac/20261231-191558-Linux.webm |
| Ubuntu | linux107.log | Mac/20261231-191558-Linux.webm |
| Gitea | git107.log, restore107.log | Mac/20261231-191345-Gitea recovery.webm |
| code-server | code111.log, code99b.log, rec106.log | Mac/20270101-025802-Code-server-restored.webm |
| PostgreSQL | db107.log, db111.log, filmdb98.log, recovery105.log | Mac/20261231-191251-Databases.webm |
| Redis | db107.log, db111.log, recover99.log | Mac/20261231-191251-Databases.webm |
| Mosquitto | db107.log, db111.log, filmdb98.log, recover99.log | Mac/20261231-191251-Databases.webm |
| Node-RED | editor143b.log, flow99.log, recover127.log | Mac/20270101-045017-Node-RED English flow.webm |
| Home Assistant | fresh179.log, recover180.log | Mac/20270101-065913-Home Assistant Restored light test.webm |
| AdGuard Home | dns.log, recoverB.log | Mac/20261231-182235-DNS-LAN.webm |
| Pi-hole | dns200.log, pi191.log, pirecover191.log | Mac/20270101-074527-Pi-hole LAN DNS.webm |
| WireGuard | access233.log, access236.log, rehearse239.log, relay102.log, route107.log, wire99.log | Mac/20270101-090539-WireGuard failover and revocation.webm |
| Nextcloud | fresh108.log, recovery105.log | Mac/20261231-184047-Nextcloud.webm |
| Syncthing | recoverB.log, sync112.log, synctest99.log | Mac/20270101-030344-Syncthing restored.webm |
| File Browser | interrupted100.log, secure2.log | Mac/20261231-185359-File Browser.webm |
| Immich | db326.log, install159b.log, live323.log, photos321.log, photos330.log, recover159.log, repeat162.log | Mac/20270101-055118-Immich restored restart.webm, Mac/20270101-122840-Astra Immich quick setup.webm, Mac/20270101-124131-Astra Immich quick setup.webm |
| PhotoPrism | filmphoto98.log, photo111.log, recovery105.log | Mac/20270101-025331-PhotoPrism recovery.webm |
| Jellyfin | play193.log, recovery195.log, recovery196.log | Mac/20270101-073543-Jellyfin Astra restored playback.webm |
| Navidrome | app112.log, navTest.log, recover99.log | Mac/20261231-183402-Navidrome.webm |
| Audiobookshelf | abs167.log, play167.log, recover167.log | Mac/20270101-060517-Audiobookshelf Playback resume.webm |
| llama.cpp | fresh108.log, llamarestore109b.log, llamatest99.log | Mac/20261231-183520-llama.cpp.webm |
| Open WebUI | fresh108.log, restore109.log | Mac/20261231-184439-Open WebUI.webm |
| Vaultwarden | full172.log, launch172.log | Mac/20270101-062157-Vaultwarden Stock image lock and unlock.webm |
| Uptime Kuma | fresh108.log, isolated119.log, recovery105.log | Mac/20270101-035307-Kuma isolated recovery.webm |
| Grafana | grafanaTest.log, rec106.log | Mac/20270101-051247-Grafana Restored.webm |

## SHA-256

```text
703efcc9848ecfdeafc2f309e3a20ba625f184f0f92bd8119f11ad7d3e21ed03  Mac/20261231-182235-DNS-LAN.webm
4b84145e3a363236c493402ab825ad02a95ac0e3115069be4eee4b309aa5ffe1  Mac/20261231-183402-Navidrome.webm
76c952fbe271d9874cfa16db62f228b870aabe3592b93b4752624c27c3fb0957  Mac/20261231-183520-llama.cpp.webm
9d14df85b03c0fbd2f761fd91a2dabc83f1a0d396cae78f7b73fd67bdbd849e7  Mac/20261231-184047-Nextcloud.webm
cd1c8c808e426d86f6d5741dba3139d27dee5114aaed7707557f44f6006c1350  Mac/20261231-184439-Open WebUI.webm
831b9db672c2620e5fdb6e1e73811f7e097f84dc4425f065c0956345f28f0694  Mac/20261231-185359-File Browser.webm
8dbada0a1361127d8c9c12d8ae2e4f3db990d52699ff636894553ef15a629f5e  Mac/20261231-191251-Databases.webm
d1f8c9bb75afe875adeb655aa953410cb28a0cbe833308674d65e3c40247cb11  Mac/20261231-191345-Gitea recovery.webm
c662969eb0492930fbcee91cbdfca90c3b9c65401ce3b656cac9cb1f6cdc9663  Mac/20261231-191558-Linux.webm
053882d7f1b57a760d3b0098041828d786c96113bd21f25dc3f10eee3fc27591  Mac/20270101-025331-PhotoPrism recovery.webm
3a6231c7f6b617403c6cf6ae2f93d662df642da26c10a26fbfb85cc2f210f49a  Mac/20270101-025802-Code-server-restored.webm
c46268866ce92dd384558f9cee982456187289219d75a5c19408efe9be22ae14  Mac/20270101-030344-Syncthing restored.webm
12c3eadf1b727bf294dd505d011678a9004e91632bdf90f6b71fecfae0893f68  Mac/20270101-035307-Kuma isolated recovery.webm
ce58e9f1004375292808b170c98dedd5b9001d898803c31592e5faab9e360af5  Mac/20270101-045017-Node-RED English flow.webm
b778b9df4b6a01f9ed74db92c56a2fe01a5b924f15930311fe21d116b8addec4  Mac/20270101-051247-Grafana Restored.webm
beeb7c188d2242882bbdec4d421abb0ed451ec66852a76086ca5e492b655e5d5  Mac/20270101-055118-Immich restored restart.webm
fe9544f5ea421206df5a4b366e45f2ba8c64ddebebf146955ed1d3254de21a9f  Mac/20270101-060517-Audiobookshelf Playback resume.webm
50152ab15dba69c80a9851a1c2e2a69460da704e6bcee8e4ecc7128aa8b4a26e  Mac/20270101-062157-Vaultwarden Stock image lock and unlock.webm
469b8f5b826032cb44bbdbb07d0e42b8dbb691f03bcb4d9f54ca94d44f9d150b  Mac/20270101-065913-Home Assistant Restored light test.webm
17dd65943d8954b9357ac9c2ae78758395d0f79ee24760ddc141daccfe6ab7dd  Mac/20270101-073543-Jellyfin Astra restored playback.webm
ea70b0a7284e2b83f511d4e3aba012dc379fa5525c0a47a34a3da538af7f66c9  Mac/20270101-074527-Pi-hole LAN DNS.webm
52a37ac62ed321c6168876a42bf017a4529e9a161d29d3d0ef564b8b5cf7da23  Mac/20270101-090539-WireGuard failover and revocation.webm
213937aaa8fe23eab2b69bc8722986a59e5010dc07551b1f6c9c45db5ae01eb7  Mac/20270101-122840-Astra Immich quick setup.webm
5d99b36dec48dd53216b4dfbde0a5db258aa852d446ab51ee143e1ab79ef9029  Mac/20270101-124131-Astra Immich quick setup.webm
2ce90c08f9ca6720e348736742dcab891acf67eea054f59d2c6cefa57e91b4b3  abs167.log
804c88b8dbb9e132fedea21c7cd9beef3e3222fd6943ee032ddd18b858dbb8dd  access233.log
1a4fa5ddc65e1b6e58adead038afcc52c1bb7db5d989d63f97c1bd711dec89c3  access236.log
43c0d2691cd7d923dfa0b93b1ac729532801ab19e2b6967eea3037765760ed91  app112.log
4d85852ff1f8960b6d1c1a9a6a0ba3e5310d9ebbe6ac2fdd48ee8b4825f9c35a  code111.log
2454103fd205fe87a4cd9caac8cf523ef840f4a0c0213c311e861234a09aa6c5  code99b.log
5924b1647d3fba5a86fa1779bd7f5923d5b0891a21ee587f07a0fc5bb8f6dd72  db107.log
1ff02e2d2f06611c86a94b47495a5a7b3515cd7c5a4a716a31cccc0715a879d8  db111.log
f49eff3316f891c3f250a793821d2377111fd6d2dcac5929f93987ef625da093  db326.log
ace0ac20bdf039fb49ccd05fd80b34cd20508d61e7f56b1efd7fcede75f540a6  dns.log
c5f57d1e656ced7ac66f15a9aaaddc9042a5f5e40d3373b6133e40ae4ee49801  dns200.log
915742d56d1ea2800e74ffe124b931381f06d7e8ef09760107f0c54bc08afefd  editor143b.log
23adabca2d28e5a1aac630074c7ba3ae65b2d198826bbe863c5f7524b889915e  filmdb98.log
bcf8436d64b66c3f36168c1a3062a5764fff80d30207039dd827dfd1c2e60256  filmphoto98.log
0da116b292aa562c2a304e848cacb61b5adca6276707f328bd5f63c9466c62d2  flow99.log
83762272f4119e8b88732e038aef4a8c2b7947c6dad9d0ea4207008d98ae68b0  fresh108.log
06e12683641d96292f51cbbda381614b74fdbbacc65bdfe437362952f4b36c23  fresh179.log
c7ef7c4f130d99264b8cf1aaf5e11c546476dbce8c3be93aa501f54282327d54  full172.log
9440e3ddcedb2d0373abc7130b7eafa5bfaba0fb73573060c526e2cecb755818  git107.log
f83f3c1f94b02cb909e8c006b878ad430673b783b4e538c30983230f27cac1fd  grafanaTest.log
5e6c8c82d3a7a86536f418a5424c9b900db19832aea2aff04dcd637b09a81c51  install159b.log
a2d2c15e8304af5fb8636017d4076d8dca42fb24579520c40a5fddbe6b958a89  interrupted100.log
5f3867a2073cd9bdebfb150976cb672f775435b4ce8b9d67f80a21e6e0f9cf5c  isolated119.log
5f7c6ad2c4b121cd0b9190332d62b5d90c1e3a7647c8ced4646e63647886c1d3  launch172.log
35ae0bb4029c9e2fdc41ee0af2bc047e5898f3b4d87fd12f2885a05c3ab81235  linux107.log
0657f7e0eedd8539b881051fcb0fc242b6e61c9f215b7bc906d2c14f980f76f8  live323.log
c0198dbf4e90980b2126a44477515b3b7adf4d73722b15ce283ddc211aba45e7  llamarestore109b.log
0ebf079488a43b4a8cf7c6b9aec5d201e109fc62c1b4fd0c972adc0d6ad68aa7  llamatest99.log
512063f0974679537bc546f6b7a5288593e3026305d761936b30361ba2db19ca  navTest.log
45f12be45e6424d19b9d2a41ddfff4589c7c46ed781ce32444acfb6d0933515d  photo111.log
5c61b651d2ed2a9868108d49b15790ae4475b6932fbbf58480fb5d88b79adc33  photos321.log
8ad08d87026b1cb3d59bd814c5cc10a9dbf9675bdffefa09a9d32724f832bbaf  photos330.log
37678e5c9de7cc9f4cc79ebc8eae1e26c8c2601aa96d642682e3939c3290e8e0  pi191.log
b548280c348486e345994d018e3475e2b27adcd1fb9b1cf9878180b18f7cf831  pirecover191.log
7252dcbf87c92d5876947748b7c9f87a95aceab8cdd3c2b1466eb897acf7cd28  play167.log
39c038f8323c1a2ca7ce31b0164d9b77dcb44b484c9fd50fe3d1dcc691ccc2ce  play193.log
9d70aebff554e961a6641b8a10c90707ee4ab56c48ae5d315168744df3518526  points100.log
5cb41564bb8736a2e759f2457f72e537ac3c550ce9f521fd34c9df88577460aa  rec106.log
436123b29e92fa1af46c5903bc442d441a49b5bbbf5657653cb637e662c49076  recover127.log
673a78f9a2bf19046ed5740866f20ea44b39e05eff47ed6cfcc527162fb09521  recover159.log
2ef7b791dd5160493aa04d2e0fdaab80ece3b6b1b6ffd970c3a86866022987ce  recover167.log
73f0d61611dcd99e6eee2b6938bbf49f97072f7420f9b28127eac3caf196b045  recover180.log
8e68ac781e2874282599cb20ef1ca35686dda3cf76ec8d0034ab512a2495c27b  recover99.log
fee60e16d2398a1e0b2212e650ded87ecd6c4cb2a3029492957a451454882d99  recoverB.log
08b13beb5649756c523d222cac7f991b4e5f3f3a09b41ff4603d62361a58b740  recovery105.log
645574d3ba762c2e5e7e3e7d69ad51edcb4cdbca9dff75774cbedb9710898452  recovery195.log
1a076c36b074dc89e324482e7c8c996d70666f751b015bfc33749b36e249083f  recovery196.log
5983c20a67d2e428d52613d9e9b803af7df14879deb2da5e3369f8b44a280603  rehearse239.log
59f56e595d03e8bcf38f18d9aa440f71ffa906c0428a44c7a4ceca8f51d93ad8  relay102.log
a606200dca8e74516ed9a4ba89e63e6f7e83bbcaff71c8df9b4b5b701ae849c9  repeat162.log
f19938508799d0c54d84430b6935852086e612d13416d0dea62a9f2598b1cd77  restore107.log
79202569b2e49dfe27781e1acb8416c750288e7e8fdecebbb9e9a85d264af7cd  restore109.log
4f588bd7b5b292aaf13544b7cff894d923706075888cc9b77db549d5e44225c0  route107.log
01f5e41cc9414681256b9b8b5546bd51051c6bdb8f82abc6a0378a298cf0245c  secure2.log
43bad1167e2e66734f6830bb5a0a565d5656978507529ceda48b081a67f1c45d  sync112.log
f5a7fe8c80dbaf7a435ffa37a870441aa332eebf3b0c33479d211fbf6de240bc  synctest99.log
3a6ab15446f331383678676b0542e8cd336e3397c734a6edf7b0fff9e25aa36d  wire99.log
```
