PRODUCT = fujimagine
PLATFORMS += atari

# SRC_DIRS may use the literal %PLATFORM% token, which expands to the chosen
# PLATFORM plus any of its combos.
SRC_DIRS = src src/%PLATFORM%

FUJINET_LIB = 5.1.1

# platforms/atari.mk copies the boot executable to this name inside the disk
# image but never defines it. picoboot runs the first file on the disk.
EXEC_NAME_ATARI = AUTORUN.SYS

# Speed matters more than recursion, which nothing here uses.
CFLAGS += -Osir -Cl
LDFLAGS += -m build/$(PRODUCT).map

include mekkogx/toplevel-rules.mk

ifneq ($(PLATFORM),)
# The server can only patch a slot tag that is whole in the disk image.
atari/disk-post::
	@LC_ALL=C grep -qa "FUJIMAGINE-SLOT:$$(printf '\007')" $(DISK) || \
	  { echo "Slot tag is split or missing in $(DISK); see src/atari/slot.s"; exit 1; }
endif
