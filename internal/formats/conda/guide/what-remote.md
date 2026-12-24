A remote repository is a cache in front of a channel such as conda-forge's, `https://conda.anaconda.org/conda-forge/`. The first request for a subdir's index, a shard or a package file goes to the upstream; later requests are answered from Quader.

- A shard index and a classic index are fresh for twenty minutes by default; then Quader asks the upstream again, so a new build upstream reaches the clients up to twenty minutes late. A shard and a package file never change once stored.
- Quader checks every package file the upstream's index lists against the `sha256` and the size of its record there and refuses one that does not match, whatever the remote's other settings. A file the index does not list (one a lock file names after the upstream moved it) is stored unverified, and its page says so; the client checks it against the hash it pinned.
- The index Quader serves names no address of the upstream: every file and every shard is fetched through this repository.
- A channel built on another one, such as bioconda or robostack on conda-forge, needs that one beside it; Quader does not pass on what the channel says of it. Best is a virtual repository with conda-forge first.
- A remote takes no publish; it answers it with `405`.
