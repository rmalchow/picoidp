## ADDED Requirements

### Requirement: Database connections
Each running process SHALL hold at most 16 connections to the database at a time.

#### Scenario: Burst of requests
- **WHEN** 50 requests that each query the database reach one process at the same time
- **THEN** at most 16 connections to the database are open, and the other requests wait for a free connection instead of opening more
