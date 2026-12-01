import { Toaster } from '@gravity-ui/uikit';

export const toaster = new Toaster();

export function notifySuccess(content: string, title = 'Готово') {
  toaster.add({
    name: `ok-${Date.now()}-${Math.random()}`,
    title,
    content,
    theme: 'success',
    autoHiding: 4000,
    isClosable: true,
  });
}

export function notifyError(content: string, title = 'Ошибка') {
  toaster.add({
    name: `err-${Date.now()}-${Math.random()}`,
    title,
    content,
    theme: 'danger',
    autoHiding: 7000,
    isClosable: true,
  });
}

export function notifyInfo(content: string, title = 'Внимание') {
  toaster.add({
    name: `info-${Date.now()}-${Math.random()}`,
    title,
    content,
    theme: 'warning',
    autoHiding: 5000,
    isClosable: true,
  });
}
