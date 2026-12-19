<script lang="ts" module>
  // Icon paths from design/*.dc.html (24×24, stroke icons).
  export const icons = {
    home: 'M3 11l9-8 9 8M5 10v10h14V10',
    lock: 'M6 11h12v10H6zM8 11V7a4 4 0 0 1 8 0v4',
    unlock: 'M6 11h12v10H6zM8 11V7a4 4 0 0 1 7.5-2',
    search: 'M11 4a7 7 0 1 0 0 14a7 7 0 1 0 0-14M21 21l-5-5',
    key: 'M8 10a6 6 0 1 0 12 0a6 6 0 1 0-12 0M9.5 14.5L3 21M5 19l2 2',
    contacts: 'M9 11a4 4 0 1 0 0-8a4 4 0 1 0 0 8M2 21c0-4 3-6 7-6s7 2 7 6M17 11a3 3 0 1 0 0-6M22 21c0-3-2-5-5-5',
    tools: 'M14 7l3-3 3 3-3 3M17 4v6M4 20l8-8M10 6l-6 6 2 2 6-6',
    settings: 'M12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M5 19l2-2M17 7l2-2',
    eye: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6a3 3 0 1 0 0-6',
    eyeOff: 'M3 3l18 18M10.6 5.1A10 10 0 0 1 12 5c6 0 10 7 10 7a17 17 0 0 1-3.2 3.9M6.6 6.6C3.8 8.4 2 12 2 12s4 7 10 7a9.7 9.7 0 0 0 5.4-1.6M9.9 9.9a3 3 0 0 0 4.2 4.2',
    close: 'M6 6l12 12M18 6L6 18',
    upload: 'M12 15V3M7 8l5-5 5 5M4 15v5h16v-5',
    folder: 'M3 6h6l2 2h10v11H3z',
    file: 'M6 3h8l4 4v14H6zM14 3v4h4M9 13h6M9 17h4',
    check: 'M5 12l5 5 9-10',
    copy: 'M9 9h11v11H9zM5 15V4h11',
    refresh: 'M4 12a8 8 0 0 1 14-5.3L20 9M20 4v5h-5M20 12a8 8 0 0 1-14 5.3L4 15M4 20v-5h5',
    info: 'M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18M12 11v6M12 7.5v.5',
    alert: 'M12 3L2 20h20zM12 10v5M12 17.5v.5',
    build: 'M4 20h16M6 16l4-12h4l4 12M8 11h8',
  } as const;
  export type IconName = keyof typeof icons;
</script>

<script lang="ts">
  interface Props {
    name: IconName;
    size?: number;
    stroke?: number;
    class?: string;
  }
  let { name, size = 18, stroke = 1.8, class: cls = '' }: Props = $props();
</script>

<svg
  class={cls}
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width={stroke}
  stroke-linecap="round"
  stroke-linejoin="round"
  aria-hidden="true"
  focusable="false"><path d={icons[name]}></path></svg>
