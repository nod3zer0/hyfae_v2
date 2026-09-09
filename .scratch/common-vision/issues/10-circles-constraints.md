# What "Circles later" forbids today

Type: grilling
Status: open
Blocked by: 01, 02

## Question

Circles are a future addition, but today's design "should be in mind that it will be part of it". Turn that into concrete constraints.

Decide which decisions taken now would make Circles expensive or impossible to add later, and which of those must be pre-empted versus knowingly accepted. Candidates:

- Do events carry a scope/visibility field from day one, or is that retrofittable?
- Can the WoT model express circle-scoped trust, or does it assume a global graph?
- Can the v3 repository schema hold encrypted / gift-wrapped content without a migration?
- Can relay selection be scoped to a member set, or does it assume public relays?

Outcome likely reduces ADRs 0009 (two circle security models) and 0010 (policy-registry governance) from full designs to a short constraints note — they describe a system with zero code and no near-term build.
