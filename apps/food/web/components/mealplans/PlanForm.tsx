import { useState } from 'react'
import { useRotateICalToken, useUpdatePlan } from '../../hooks/mealplans/useMealPlans'
import type { UpdatePlanInput } from '../../hooks/mealplans/useMealPlans'
import type { Plan } from '@/lib/gen/mealplans/v1/mealplans_pb'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Checkbox } from '@/components/ui/checkbox'
import { Alert } from '@/components/ui/alert'
import { ConfirmDialog } from '@/components/ui/dialog'

interface PlanFormProps {
  plan: Plan
  onSave: (id: string) => void
  onCancel: () => void
}

const SLOT_NAMES = ['breakfast', 'noon', 'evening']

export default function PlanForm({ plan, onSave, onCancel }: PlanFormProps) {
  const [name, setName] = useState(plan.name)
  const [hiddenSlots, setHiddenSlots] = useState<string[]>(plan.icalHideSlots)
  const [hidePast, setHidePast] = useState(plan.icalHidePast)
  const [error, setError] = useState<string | null>(null)
  const [confirmReset, setConfirmReset] = useState(false)
  const [resetDone, setResetDone] = useState(false)
  const [resetting, setResetting] = useState(false)

  const updatePlan = useUpdatePlan()
  const rotateICalToken = useRotateICalToken()

  const handleResetLink = async () => {
    setError(null)
    setResetting(true)
    try {
      await rotateICalToken(plan.id)
      setResetDone(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to reset iCal link.')
    } finally {
      setResetting(false)
      setConfirmReset(false)
    }
  }

  const toggleSlot = (slot: string) => {
    setHiddenSlots((prev) =>
      prev.includes(slot) ? prev.filter((s) => s !== slot) : [...prev, slot]
    )
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    try {
      const req: UpdatePlanInput = {
        id: plan.id,
        name,
        icalHideSlots: hiddenSlots,
        icalHidePast: hidePast
      }
      await updatePlan(req)
      onSave(plan.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save plan.')
    }
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      <div className="space-y-1.5">
        <Label htmlFor="plan-name">Plan name</Label>
        <Input
          id="plan-name"
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
        />
      </div>

      <div className="space-y-2">
        <p className="text-sm font-medium text-subtle">iCal — Hide meal slots</p>
        <div className="flex flex-wrap gap-4">
          {SLOT_NAMES.map((slot) => (
            <Checkbox
              key={slot}
              checked={hiddenSlots.includes(slot)}
              onChange={() => toggleSlot(slot)}
              label={slot.charAt(0).toUpperCase() + slot.slice(1)}
            />
          ))}
        </div>
      </div>

      <Checkbox
        id="ical-hide-past"
        checked={hidePast}
        onChange={(e) => setHidePast(e.target.checked)}
        label={<span className="text-sm font-medium">iCal — Hide past events</span>}
      />

      <div className="space-y-2">
        <p className="text-sm font-medium text-subtle">iCal — Link</p>
        {resetDone ? (
          <p className="text-sm text-subtle">
            Link reset. Copy the new one from the plan page; the old one no longer works.
          </p>
        ) : (
          <Button type="button" variant="secondary" onClick={() => setConfirmReset(true)}>
            Reset iCal link
          </Button>
        )}
        <ConfirmDialog
          open={confirmReset}
          onOpenChange={setConfirmReset}
          title="Reset the iCal link?"
          description="Calendars subscribed to the old link stop updating."
          confirmLabel="Reset link"
          cancelLabel="Keep link"
          pendingLabel="Resetting…"
          destructive
          pending={resetting}
          onConfirm={() => void handleResetLink()}
        />
      </div>

      {error && <Alert tone="danger">{error}</Alert>}

      <div className="flex gap-2">
        <Button type="submit" className="flex-1">
          Save
        </Button>
        <Button type="button" variant="secondary" onClick={onCancel} className="flex-1">
          Cancel
        </Button>
      </div>
    </form>
  )
}
