# Trains: product

A better SNCB app for the owner's own journeys.

## Intent

- Replace the SNCB app for planning and following journeys.
- When a delay or cancellation hits the journey being followed, guide the owner to the options they now have instead of leaving them to search again.

## Not

- Running our own timetable data: iRail provides it.

## Tried and rejected

So nothing here is tried again without a new reason.

**iRail**

- Our own GTFS import and router: the largest schema, constant realtime polling and heap spikes for a handful of requests a month, plus correlation bugs.
