#!/usr/bin/env python3
"""Targeted login/resend UI check through the real compiled frontend; synthetic HTTP only."""
import importlib.util
import os
from pathlib import Path
from playwright.sync_api import sync_playwright,expect

spec=importlib.util.spec_from_file_location('auth_ui_fixture',Path(__file__).with_name('auth-ui-mock.py'))
f=importlib.util.module_from_spec(spec);spec.loader.exec_module(f)
def clean_login(page):
 f.heading(page,'Вход')
 expect(page.get_by_role('button',name='Не получили письмо?',exact=True)).to_have_count(0)
 expect(page.get_by_role('button',name='Запросить новое письмо',exact=True)).to_have_count(0)
 expect(page.get_by_role('button',name='Создать аккаунт',exact=True)).to_be_visible()
 expect(page.get_by_role('button',name='Забыли пароль?',exact=True)).to_be_visible()

def run(context,label):
 fx=f.Fixture(context);page=context.new_page()
 errors=[];page.on('pageerror',lambda e: errors.append(type(e).__name__))
 f.goto(page);clean_login(page)
 # All generic credential rejections give the same action and copy, not a
 # verified/unverified/account-existence hint from the backend.
 copies=[]
 for code,email in [(401,'pending@example.invalid'),(401,'unknown@example.invalid'),(400,'unknown@example.invalid'),(403,'unknown@example.invalid')]:
  f.goto(page);clean_login(page)
  fx.custom['login']=code
  f.fill(page,'input[name=email]',email);f.fill(page,'input[name=password]',f.PW)
  f.click(page,'Войти');expect(page.get_by_role('alert')).to_contain_text('Не удалось войти')
  copies.append(page.get_by_role('alert').inner_text())
  expect(page.get_by_role('button',name='Запросить новое письмо',exact=True)).to_be_visible()
  f.click(page,'Запросить новое письмо');f.heading(page,'Письмо подтверждения')
  f.fill(page,'input[name=email]',email);f.click(page,'Отправить письмо')
  f.heading(page,'Проверьте почту');assert fx.latest('auth/resend',['email'])=={'email':email}
  f.click(page,'Вернуться ко входу');clean_login(page)
 assert len(set(copies))==1
 print('GENERIC_REJECTION_AND_CONTEXTUAL_RESEND_PASS',label,flush=True)
 # Register; the waiting screen still explicitly provides the resend action.
 f.click(page,'Создать аккаунт');f.heading(page,'Регистрация')
 expect(page.get_by_role('button',name='Не получили письмо?',exact=True)).to_be_visible()
 f.fill(page,'input[name=name]','Тест');f.fill(page,'input[name=username]','entryqa')
 f.fill(page,'input[name=email]','pending@example.invalid')
 f.fill(page,'input[name=password]',f.PW);f.fill(page,'input[name=repeat]',f.PW)
 f.click(page,'Создать аккаунт');f.heading(page,'Проверьте почту')
 f.click(page,'Запросить новое письмо');f.heading(page,'Письмо подтверждения')
 f.fill(page,'input[name=email]','pending@example.invalid');f.click(page,'Отправить письмо')
 f.heading(page,'Проверьте почту')
 page.close()
 # New page/window and no transient UI state: registration remains available
 # from clean login, and sends exactly one resend request if the person opts in.
 page=context.new_page();page.on('pageerror',lambda e: errors.append(type(e).__name__))
 f.goto(page);clean_login(page)
 f.click(page,'Создать аккаунт');f.heading(page,'Регистрация')
 f.click(page,'Не получили письмо?');f.heading(page,'Письмо подтверждения')
 resend_copy=[]
 for email in ('pending@example.invalid','unknown@example.invalid'):
  f.fill(page,'input[name=email]',email);n=len(fx.posts)
  f.click(page,'Отправить письмо');f.heading(page,'Проверьте почту')
  assert len(fx.posts)==n+1 and fx.latest('auth/resend',['email'])=={'email':email}
  resend_copy.append(page.locator('.line-auth-main').inner_text())
  f.click(page,'Запросить новое письмо');f.heading(page,'Письмо подтверждения')
 assert resend_copy[0]==resend_copy[1]
 # Ordinary password reset still reachable; mail-link screen still has resend.
 f.click(page,'Вернуться ко входу');clean_login(page);f.click(page,'Забыли пароль?')
 f.heading(page,'Восстановление пароля')
 f.goto(page,'#dialog-auth=verify&token='+f.TOKEN);f.heading(page,'Подтверждение почты')
 expect(page.get_by_role('button',name='Запросить новое письмо',exact=True)).to_be_visible()
 f.no_leak(page,fx);assert not errors
 print('CLOSED_WINDOW_REGISTER_RESEND_AND_VERIFY_PASS',label,flush=True)
def main():
 with sync_playwright() as pw:
  browser=pw.chromium.launch(executable_path=os.environ.get('DIALOG_CHROMIUM','/usr/bin/chromium'),headless=True,chromium_sandbox=True)
  for label,w,h,theme,embedded in [('desktop-light',1440,900,'light',False),('mobile-dark',390,844,'dark',False),('embedded-desktop',760,520,'dark',True)]:
   c=browser.new_context(viewport={'width':w,'height':h},color_scheme=theme)
   if embedded:c.add_init_script('window.dialogDesktop={};')
   run(c,label);c.close()
  browser.close()
 print('AUTH_ENTRY_UI_PASS real Chromium with sandbox, synthetic HTTP; native Windows NOT RUN',flush=True)
if __name__=='__main__':
 try:main()
 finally:f.srv.shutdown();f.srv.server_close()
