import { enUS } from './en-us';
import { zhCN } from './zh-cn';
import { useLocaleStore } from '../stores/locale';

export function useLocaleText() {
  const locale = useLocaleStore((state) => state.locale);
  return locale === 'en-US' ? enUS : zhCN;
}
