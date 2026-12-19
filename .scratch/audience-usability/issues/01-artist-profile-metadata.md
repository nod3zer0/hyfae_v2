# 01: Artist profile metadata

Status: resolved

Kind-0 now carries `about` and `website` alongside name/avatar. The existing
`nodes.description` stores about; a migrated `website` column stores the site.
Set/get, ingest, current signed metadata, editor, and public profile header all
preserve them. Websites are limited to http(s), about to 4000 bytes.

Verified: Go profile and SQL store suites, API/ERD regeneration, editor field
and save tests, public header widget test, localization generation, analyzer.
