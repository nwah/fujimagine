# The app's name; the results are r2r/atari/app.com and app.atr.
PRODUCT = app
PLATFORMS = atari

# All .c and .s files in these folders are compiled and linked.
SRC_DIRS = src

# Kept in _cache/, so no download is needed.
FUJINET_LIB = 5.1.1

EXEC_NAME_ATARI = AUTORUN.SYS

CFLAGS += -Osir -Cl
LDFLAGS += -m build/$(PRODUCT).map
# Keeps the stack clear of screens larger than GRAPHICS 0: 0x0400 is enough for
# GRAPHICS 12; the 8K modes (8 to 11, 15) need 0x2000.
LDFLAGS += -Wl -D,__RESERVED_MEMORY__=0x0400

include mekkogx/toplevel-rules.mk
