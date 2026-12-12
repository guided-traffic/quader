Ollama has no registry setting: the first part of a model's name is the host of its registry, and Ollama asks that host's `/v2/`. The repository answers a model's name only on a host your operator binds to it (`endpoints.<name>.hostRoots` of the installation's values). One host serves one repository.

Names compare without regard to case: `Team/Llama3.2` and `team/llama3.2` are one model.
