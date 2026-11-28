# platform-team

Last reviewed 2026-08-06.

## Job queue

Register id `job-queue`, queue.

Depends on nothing we know of.

## Shared database

Register id `postgres`, datastore.

Depends on nothing we know of.

## Secret store

Register id `secret-store`, infrastructure.

Depends on nothing we know of.

## Scheduler

Register id `cron`, infrastructure.

Depends on:

- Secret store (data)
- Job queue (service call)

