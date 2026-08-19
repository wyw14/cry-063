package main

import "example.com/cry063/offlinepack/internal/repository"

func repositoryStore() *repository.MemoryStore { return repository.NewMemoryStore() }
