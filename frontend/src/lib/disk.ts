import type { DiskUsage } from '@/types/api';

function normalizedMountPoint(path: string): string {
  const normalized = path.replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();
  return normalized || '/';
}

function isSystemFilesystem(disk: DiskUsage): boolean {
  const mountPoint = normalizedMountPoint(disk.path);
  return mountPoint === '/' || mountPoint === 'c:';
}

function compareText(left: string, right: string): number {
  if (left < right) return -1;
  if (left > right) return 1;
  return 0;
}

/** Selects the host's root/system volume, or the largest remaining mount. */
export function selectPrimaryDisk(disks: DiskUsage[]): DiskUsage | undefined {
  return [...disks].sort((left, right) => {
    const leftIsSystem = isSystemFilesystem(left);
    const rightIsSystem = isSystemFilesystem(right);
    if (leftIsSystem !== rightIsSystem) return leftIsSystem ? -1 : 1;

    if (left.total_bytes !== right.total_bytes) {
      return left.total_bytes > right.total_bytes ? -1 : 1;
    }

    const pathOrder = compareText(normalizedMountPoint(left.path), normalizedMountPoint(right.path));
    if (pathOrder !== 0) return pathOrder;
    const exactPathOrder = compareText(left.path, right.path);
    if (exactPathOrder !== 0) return exactPathOrder;
    return compareText(left.filesystem, right.filesystem);
  })[0];
}
