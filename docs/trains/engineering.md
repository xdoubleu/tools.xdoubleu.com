# Trains: engineering

How Trains is built, and the technical decisions behind it.

## Not

- Running our own timetable data: iRail provides it.

## Tried and rejected

So nothing here is tried again without a new reason.

**iRail**

- Our own GTFS import and router: the largest schema, constant realtime polling and heap spikes for a handful of requests a month, plus correlation bugs.
