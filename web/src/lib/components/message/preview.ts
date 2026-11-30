export const widths = { desktop: '100%', tablet: '768px', mobile: '375px' } as const;
export type PreviewWidth = keyof typeof widths;
