# Status

| Area | State |
| --- | --- |
| App window, search, levels, themes | Done |
| Hardware detection | Linux. No refresh rates, SMART or memory modules yet |
| Live monitoring | Linux. GPU counters for AMD only |
| Transactions, rollback, crash recovery | Done, tested against a fake kernel tree |
| CPU, memory, storage, network, power settings | Linux, 48 definitions. Some appear once per drive, port or card |
| GPU settings | AMD performance level only |
| Processes and services | Not started |
| Cleanup | Not started |
| Games | Steam detection, temporary boosts, with/without comparison. No Heroic, Lutris or Epic. Boost untested on a real kernel |
| Synthetic benchmarks | Not started |
| Windows | Not started. The current code builds for Linux only |

## Own resource use

Measured on a 6-core desktop with the This PC page open in headless gamescope, over 60 seconds on an idle desktop: about 2% of one core and 205 MB (PSS), of which the WebKit processes use 124 MB. Readings that jump by more than 15 points are animated, so expect up to about 4% while the load swings. There is no background service. Sampling stops when the window is hidden, and on pages without live readings (Power, Changes, search).
