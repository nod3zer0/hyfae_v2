# mattn/go-sqlite3 compiles FTS5 only under this tag. Every native Go
# recipe enters through one of the two Makefiles that include this file;
# the browser driver already includes FTS5 and needs no equivalent tag.
# NewStore also verifies the module at boot, so a direct go invocation
# that bypasses this file fails at migration time instead of at first use.
ifeq (,$(findstring sqlite_fts5,$(GOFLAGS)))
GOFLAGS := $(strip $(GOFLAGS) -tags=sqlite_fts5)
endif
export GOFLAGS
