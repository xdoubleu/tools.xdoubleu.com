# iRail

Where train data comes from.

## Intent

- Trains reads stations, journeys and live train state from the iRail API, within its rate limit and with short caching, instead of running its own GTFS pipeline.

## Not

- Our own GTFS import and router: the largest schema, constant realtime polling and heap spikes for a handful of requests a month, plus correlation bugs.
