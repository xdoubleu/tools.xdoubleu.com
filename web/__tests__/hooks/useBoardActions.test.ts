import { act, renderHook } from '@testing-library/react'
import type { DragEvent } from 'react'
import { create } from '@bufbuild/protobuf'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useBoardActions } from '@/hooks/useBoardActions'
import { TaskSchema, TaskStatus } from '@/lib/gen/factory/v1/factory_pb'

const move = vi.fn()
vi.mock('@/hooks/useFactory', () => ({
  useFactoryActions: () => ({ setPickupPaused: vi.fn(), move })
}))

const drop = (id: string) =>
  // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- a minimal event
  ({
    preventDefault: vi.fn(),
    dataTransfer: { getData: () => id }
  }) as unknown as DragEvent<HTMLElement>

describe('useBoardActions', () => {
  const task = create(TaskSchema, { id: 't1', status: TaskStatus.BACKLOG })

  beforeEach(() => move.mockReset().mockResolvedValue({}))

  it('moves a dropped card only to another column', () => {
    const { result } = renderHook(() => useBoardActions([task], false))
    act(() => result.current.onDrop(TaskStatus.BACKLOG)(drop('t1')))
    act(() => result.current.onDrop(TaskStatus.DONE)(drop('unknown')))
    expect(move).not.toHaveBeenCalled()
    act(() => result.current.onDrop(TaskStatus.DONE)(drop('t1')))
    expect(move).toHaveBeenCalledWith('t1', TaskStatus.DONE)
  })

  it('ignores a drop before the tasks are loaded', () => {
    const { result } = renderHook(() => useBoardActions(undefined, false))
    act(() => result.current.onDrop(TaskStatus.DONE)(drop('t1')))
    expect(move).not.toHaveBeenCalled()
  })
})
