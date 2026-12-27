/* SPDX-FileCopyrightText: 2026 Ryofiles contributors */
/* SPDX-License-Identifier: GPL-3.0-only */

/*
 * A folder tree behind one slow head, for tests/slow-drive.sh.
 *
 * It passes SRC through read-only and waits SLOWDISK_SEEK (150 ms by default)
 * for every directory read and for the first read of every file, all under one
 * lock, so reads truly wait for each other the way they do on a spinning USB
 * disk. Data after the first block goes at SLOWDISK_KBPS (40 MB/s by default),
 * shared by whoever is reading.
 *
 * Reading a folder brings the names and the dates of all its files in one
 * pass, so a name under a folder that was read since the mount is asked for
 * without another movement, as it is on a real disk. Names and attributes also
 * stay in the kernel for a second.
 *
 * build: cc -O2 -o slowdisk tests/slowdisk.c $(pkg-config --cflags --libs fuse3)
 * run:   slowdisk SRC MNT [-f]
 */

#define _GNU_SOURCE
#define FUSE_USE_VERSION 31
#include <fuse3/fuse.h>
#include <dirent.h>
#include <errno.h>
#include <limits.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <sys/statvfs.h>
#include <sys/types.h>
#include <unistd.h>

static const char *root;
static long seek_us = 150000;      /* one movement of the head */
static long kbps = 40000;          /* 40 MB/s, in KiB per second */
static pthread_mutex_t head = PTHREAD_MUTEX_INITIALIZER;

/* Hold the one head for a while. Everything that waits, waits here. */
static void hold(long us)
{
    if (us <= 0)
        us = 1;
    pthread_mutex_lock(&head);
    usleep((useconds_t) us);
    pthread_mutex_unlock(&head);
}

static void hold_seek(void)
{
    hold(seek_us);
}

/* One movement brings the whole directory block, so the names under a folder
 * that was read since the mount stand in front of the head already. */
#define BUCKETS 1024
static pthread_mutex_t seen_lock = PTHREAD_MUTEX_INITIALIZER;
static struct seen_entry
{
    struct seen_entry *next;
    char dir[1];
} *seen_buckets[BUCKETS];

static int folder_touched(const char *path)
{
    char cut[PATH_MAX], *slash;
    unsigned hash = 1469598103u;
    struct seen_entry **slot, *entry;
    int fresh = 0;

    if (!path || strlen(path) >= sizeof cut)
        return 1;
    strcpy(cut, path);
    slash = strrchr(cut, '/');
    if (!slash)
        return 1;
    *slash = 0;
    if (!cut[0])
        strcpy(cut, "/");

    for (const char *c = cut; *c; c++)
        hash = (hash ^ (unsigned char) *c) * 1099511628211u;
    slot = &seen_buckets[hash % BUCKETS];
    pthread_mutex_lock(&seen_lock);
    for (entry = *slot; entry; entry = entry->next)
        if (!strcmp(entry->dir, cut))
            break;
    if (!entry) {
        entry = malloc(sizeof *entry + strlen(cut));
        if (entry) {
            strcpy(entry->dir, cut);
            entry->next = *slot;
            *slot = entry;
        }
        fresh = 1;
    }
    pthread_mutex_unlock(&seen_lock);
    return fresh;
}

static void hold_name(const char *path)
{
    if (folder_touched(path))
        hold_seek();
}

/* One movement to bring the first block, then the bytes at the disk rate. */
static void hold_read(size_t bytes)
{
    hold(seek_us + (long) (bytes / 1024 * 1000000L / kbps));
}

static char *source(const char *path)
{
    char *full = malloc(strlen(root) + strlen(path) + 2);

    if (!full)
        return NULL;
    sprintf(full, "%s%s", root, path);
    return full;
}

/* The whole directory is read at once, so a listing costs one movement. */
struct dir_entries
{
    size_t count;
    char **names;
    struct stat *st;
};

struct handle
{
    int fd;
    struct dir_entries *list;
    int first;
};

static void free_list(struct dir_entries *list)
{
    if (!list)
        return;
    for (size_t i = 0; i < list->count; i++)
        free(list->names[i]);
    free(list->names);
    free(list->st);
    free(list);
}

static int slow_getattr(const char *path, struct stat *st, struct fuse_file_info *fi)
{
    char *full = source(path);
    int out;

    (void) fi;
    if (!full)
        return -ENOMEM;
    hold_name(path);
    out = stat(full, st) == 0 ? 0 : -errno;
    free(full);
    return out;
}

static int slow_readlink(const char *path, char *buf, size_t size)
{
    char *full = source(path);
    int out;

    if (!full)
        return -ENOMEM;
    hold_name(path);
    out = readlink(full, buf, size - 1);
    free(full);
    if (out < 0)
        return -errno;
    buf[out] = '\0';
    return 0;
}

static int slow_opendir(const char *path, struct fuse_file_info *fi)
{
    char *full = source(path);
    DIR *dir;
    struct dir_entries *list;
    struct handle *h;
    struct dirent *row;

    if (!full)
        return -ENOMEM;
    hold_seek();
    dir = opendir(full);
    free(full);
    if (!dir)
        return -errno;

    list = calloc(1, sizeof *list);
    h = calloc(1, sizeof *h);
    if (!list || !h)
    {
        closedir(dir);
        free(list);
        free(h);
        return -ENOMEM;
    }
    while ((row = readdir(dir)))
    {
        char **names = realloc(list->names, (list->count + 1) * sizeof *names);
        struct stat *st = realloc(list->st, (list->count + 1) * sizeof *st);

        if (!names || !st)
        {
            free(names);
            free(st);
            break;
        }
        list->names = names;
        list->st = st;
        names[list->count] = strdup(row->d_name);
        memset(&st[list->count], 0, sizeof *st);
        if (!names[list->count])
            break;
        if (row->d_type != DT_UNKNOWN)
            st[list->count].st_mode = (mode_t) row->d_type << 12;
        else
        {
            /* The whole directory is one movement, so these are free. */
            char *full = malloc(strlen(root) + strlen(path) + strlen(row->d_name) + 3);

            if (full)
            {
                sprintf(full, "%s%s/%s", root, path, row->d_name);
                lstat(full, &st[list->count]);
                free(full);
            }
        }
        list->count++;
    }
    closedir(dir);

    h->list = list;
    h->fd = -1;
    fi->fh = (uint64_t) (uintptr_t) h;
    return 0;
}

static int slow_readdir(const char *path, void *buf, fuse_fill_dir_t filler,
                        off_t offset, struct fuse_file_info *fi,
                        enum fuse_readdir_flags flags)
{
    struct handle *h = (struct handle *) (uintptr_t) fi->fh;

    (void) path;
    (void) flags;
    for (size_t i = (size_t) offset; i < h->list->count; i++)
    {
        /* The type comes with the name, so a listing needs no extra lookup. */
        if (filler(buf, h->list->names[i], &h->list->st[i], (off_t) i + 1, 0))
            return 0;
    }
    return 0;
}

static int slow_releasedir(const char *path, struct fuse_file_info *fi)
{
    struct handle *h = (struct handle *) (uintptr_t) fi->fh;

    (void) path;
    if (h)
    {
        free_list(h->list);
        free(h);
    }
    return 0;
}

static int slow_open(const char *path, struct fuse_file_info *fi)
{
    char *full = source(path);
    int fd;

    if (!full)
        return -ENOMEM;
    if ((fi->flags & O_ACCMODE) != O_RDONLY)
    {
        free(full);
        return -EROFS;
    }
    fd = open(full, fi->flags & (O_RDONLY | O_NOFOLLOW));
    free(full);
    if (fd < 0)
        return -errno;

    struct handle *h = calloc(1, sizeof *h);

    if (!h)
    {
        close(fd);
        return -ENOMEM;
    }
    h->fd = fd;
    h->first = 1;
    fi->fh = (uint64_t) (uintptr_t) h;
    return 0;
}

static int slow_read(const char *path, char *buf, size_t size, off_t offset,
                     struct fuse_file_info *fi)
{
    struct handle *h = (struct handle *) (uintptr_t) fi->fh;
    ssize_t got;

    (void) path;
    /* The head carries the buffer, so two readers share one disk. */
    if (h->first)
    {
        h->first = 0;
        hold_read(size);
    }
    else
    {
        hold(size / 1024 * 1000000L / kbps);
    }
    got = pread(h->fd, buf, size, offset);
    if (got < 0)
        return -errno;
    return (int) got;
}

static int slow_release(const char *path, struct fuse_file_info *fi)
{
    struct handle *h = (struct handle *) (uintptr_t) fi->fh;

    (void) path;
    if (h)
    {
        if (h->fd >= 0)
            close(h->fd);
        free(h);
    }
    return 0;
}

static int slow_access(const char *path, int mask)
{
    char *full = source(path);
    int out;

    if (!full)
        return -ENOMEM;
    hold_name(path);
    out = access(full, mask) == 0 ? 0 : -errno;
    free(full);
    return out;
}

static int slow_statfs(const char *path, struct statvfs *st)
{
    char *full = source(path);
    int out;

    if (!full)
        return -ENOMEM;
    hold_seek();
    out = statvfs(full, st) == 0 ? 0 : -errno;
    free(full);
    return out;
}

static void *slow_init(struct fuse_conn_info *conn, struct fuse_config *cfg)
{
    (void) conn;
    cfg->attr_timeout = 1.0;
    cfg->entry_timeout = 1.0;
    cfg->negative_timeout = 1.0;
    cfg->use_ino = 0;
    return NULL;
}

static const struct fuse_operations ops = {
    .getattr = slow_getattr,
    .readlink = slow_readlink,
    .opendir = slow_opendir,
    .readdir = slow_readdir,
    .releasedir = slow_releasedir,
    .open = slow_open,
    .read = slow_read,
    .release = slow_release,
    .access = slow_access,
    .statfs = slow_statfs,
    .init = slow_init,
};

int main(int argc, char **argv)
{
    const char *seek = getenv("SLOWDISK_SEEK"), *rate = getenv("SLOWDISK_KBPS");
    char *argv2[8], *ro = "-o", *mnt;
    int out, n = 0;

    if (argc < 3)
    {
        fprintf(stderr, "usage: slowdisk SRC MOUNT [-f]\n");
        return 2;
    }
    root = realpath(argv[1], NULL);
    mnt = argv[2];
    if (!root)
    {
        perror(argv[1]);
        return 2;
    }
    if (seek)
        seek_us = atol(seek) * 1000;
    if (rate)
        kbps = atol(rate);

    /* fuse_main wants its own argv: the source is ours, not the library's. */
    argv2[n++] = argv[0];
    argv2[n++] = ro;
    argv2[n++] = "fsname=slowdisk,ro";
    for (int i = 3; i < argc && n < 7; i++)
        argv2[n++] = argv[i];
    argv2[n++] = mnt;
    argv2[n] = NULL;

    out = fuse_main(n, argv2, &ops, NULL);
    free((void *) root);
    return out;
}
