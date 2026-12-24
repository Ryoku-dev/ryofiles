// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A disk that is busy: every flush takes as long as DISK_WAIT says (ms), and the ones
// the first thread of the program asks for are written down in DISK_LOG.
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/syscall.h>
#include <unistd.h>

static int late(const char *name, int fd)
{
    int (*real)(int) = (int (*)(int))dlsym(RTLD_NEXT, name);
    const char *wait = getenv("DISK_WAIT"), *log = getenv("DISK_LOG");
    if (log && syscall(SYS_gettid) == getpid()) {
        char link[64], path[4096];
        snprintf(link, sizeof link, "/proc/self/fd/%d", fd);
        ssize_t size = readlink(link, path, sizeof path - 1);
        path[size < 0 ? 0 : size] = 0;
        FILE *file = fopen(log, "a");
        if (file) {
            fprintf(file, "%s\n", path);
            fclose(file);
        }
    }
    usleep(wait ? atoi(wait) * 1000 : 0);
    return real(fd);
}
int fsync(int fd) { return late("fsync", fd); }
int fdatasync(int fd) { return late("fdatasync", fd); }
