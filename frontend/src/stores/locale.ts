import { create } from 'zustand';

export type AppLocale = 'zh-CN' | 'en-US';

type LocaleState = {
  locale: AppLocale;
  setLocale: (locale: AppLocale) => void;
};

const storageKey = 'go-job-locale';

function loadLocale(): AppLocale {
  if (typeof window === 'undefined') {
    return 'zh-CN';
  }
  const saved = window.localStorage.getItem(storageKey);
  return saved === 'en-US' ? 'en-US' : 'zh-CN';
}

export const useLocaleStore = create<LocaleState>((set) => ({
  locale: loadLocale(),
  setLocale: (locale) => {
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(storageKey, locale);
    }
    set({ locale });
  }
}));
