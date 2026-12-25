"""Starting programs, and noticing the ones that run away."""
import errno
import os
import resource
import subprocess
import time
from pathlib import Path

MOST = 300                                            # processes of one command
LARGEST = 5 * 2 ** 30                                 # bytes of one file a command writes
SHORT = (errno.EAGAIN, errno.ENOMEM, errno.EMFILE, errno.ENFILE)      # the machine is full for the moment


def start(command, tries=0, waiting=lambda seconds, error: time.sleep(seconds), **options):
    """Popen that waits while the machine has no room for another process, instead of ending the task. tries=0: no limit."""
    n = 0
    while True:
        try:
            return subprocess.Popen(command, **options)
        except OSError as error:
            n += 1
            if error.errno not in SHORT or n == tries:
                raise
            waiting(min(30, 2 ** min(n - 1, 5)), error)


def small_files():
    """Runs in the child: `yes > file` must not fill the disk."""
    try:
        hard = resource.getrlimit(resource.RLIMIT_FSIZE)[1]
        resource.setrlimit(resource.RLIMIT_FSIZE, (LARGEST if hard == resource.RLIM_INFINITY else min(LARGEST, hard), hard))
    except (OSError, ValueError):
        pass


def size(group):
    """(processes, bytes of memory) of a process group. Stops counting above MOST: they multiply meanwhile."""
    count = used = 0
    if Path("/proc/self/stat").exists():
        page = os.sysconf("SC_PAGE_SIZE")
        for name in reversed(os.listdir("/proc")):    # the newest first
            if count > MOST:
                break
            if name.isdigit():
                try:
                    fields = Path("/proc", name, "stat").read_text("utf-8", "replace").rpartition(")")[2].split()
                except OSError:                       # it ended meanwhile
                    continue
                if int(fields[2]) == group:
                    count, used = count + 1, used + int(fields[21]) * page
        return count, used
    try:                                              # macOS
        rows = subprocess.run(["ps", "-A", "-o", "pgid=,rss="], capture_output=True, text=True, timeout=10).stdout.splitlines()
    except (OSError, subprocess.SubprocessError) as error:
        return (MOST + 1 if getattr(error, "errno", 0) in SHORT else 0), 0      # no room even for ps
    for row in rows:
        fields = row.split()
        if len(fields) == 2 and fields[0] == str(group):
            count, used = count + 1, used + int(fields[1]) * 1024
    return count, used


def runaway(group):
    """Why this command has to be stopped now, or ''. A small model wrote a script that starts itself: the whole machine stood still."""
    count, used = size(group)
    if count > MOST:
        return f"it started more than {MOST} processes. Does a script start itself?"
    if used > os.sysconf("SC_PHYS_PAGES") * os.sysconf("SC_PAGE_SIZE") / 2:
        return "it used more than half of the memory. Does a loop never end?"
    return ""
