import type { GPUUsage } from '@/types/api';

export function gpuDeviceTypeLabel(gpu: GPUUsage): string {
  if (gpu.device_type === 'integrated') return 'Integrated GPU';
  if (gpu.device_type === 'discrete') return 'Dedicated GPU';
  return 'GPU';
}

export function gpuMemoryTypeLabel(gpu: GPUUsage): string {
  if (gpu.memory_type === 'shared') return 'Shared system memory';
  if (gpu.memory_type === 'dedicated') return 'Dedicated VRAM';
  return 'GPU memory';
}
