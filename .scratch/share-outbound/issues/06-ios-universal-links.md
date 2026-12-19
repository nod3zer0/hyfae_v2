# 06: iOS Universal Links association

Status: open

Custom `hyfae://` links already work on iOS. Universal HTTPS links additionally
need the owner's Apple team ID, an associated-domain entitlement, and an
`apple-app-site-association` file whose `appIDs` matches that team and bundle ID.
These values are not present in this checkout, so no placeholder association is
shipped. Implement after the owner supplies the Apple team ID; Android App Links
and browser anonymous reading are complete and independently verified.
