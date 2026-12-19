// First-run wizard state machine (D-025). Pure, unit-tested.

export type WizardStep = 'welcome' | 'vault' | 'restore' | 'backup' | 'share' | 'done';
export type WizardMode = 'create' | 'restore';

/** The five stepper entries; restore shares the "Create key" slot. */
export const stepperSteps = ['createKey', 'vaultPass', 'backup', 'share', 'done'] as const;

/** stepperIndex maps a step to its 0-based stepper position. */
export function stepperIndex(s: WizardStep): number {
  switch (s) {
    case 'welcome':
      return 0;
    case 'vault':
      return 1;
    case 'restore':
    case 'backup':
      return 2;
    case 'share':
      return 3;
    case 'done':
      return 4;
  }
}

/** next returns the step after s. A restored key is already backed up. */
export function next(s: WizardStep, mode: WizardMode): WizardStep {
  switch (s) {
    case 'welcome':
      return 'vault';
    case 'vault':
      return mode === 'restore' ? 'restore' : 'backup';
    case 'restore':
      return 'share';
    case 'backup':
      return 'share';
    case 'share':
    case 'done':
      return 'done';
  }
}

/** back returns the step before s ('' if there's none). */
export function back(s: WizardStep, mode: WizardMode): WizardStep | '' {
  switch (s) {
    case 'welcome':
      return '';
    case 'vault':
      return 'welcome';
    case 'restore':
    case 'backup':
      return 'vault';
    case 'share':
      return mode === 'restore' ? 'restore' : 'backup';
    case 'done':
      return 'share';
  }
}

/** parseStep accepts a step name (dev screenshots); anything else → welcome. */
export function parseStep(s: string | null): WizardStep {
  const all: WizardStep[] = ['welcome', 'vault', 'restore', 'backup', 'share', 'done'];
  return all.includes(s as WizardStep) ? (s as WizardStep) : 'welcome';
}
