import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import { OrganisationAdmin, UserAdmin } from './Administration';
import { Reports } from './Reports';
import { App } from './App';

it('creates an organisation and exposes a private invitation link', async () => {
  const fetch = vi.fn(async (path: string, options?: RequestInit) => {
    if (path === '/api/v1/organisations' && options?.method === 'POST') return Response.json({organisation:{id:'org',name:'Example'},invitation:{account:{id:'manager'},invitation_token:'test-invitation-token',email_sent:false}},{status:201});
    return Response.json([]);
  });
  vi.stubGlobal('fetch', fetch);
  render(<OrganisationAdmin />); const actor = userEvent.setup();
  await actor.type(screen.getByLabelText('Organisation name'),'Example');
  await actor.type(screen.getByLabelText('Fleet manager name'),'Manager');
  await actor.type(screen.getByLabelText('Fleet manager email'),'manager@example.test');
  await actor.click(screen.getByRole('button',{name:'Create organisation'}));
  expect((await screen.findByLabelText('Invitation link') as HTMLInputElement).value).toContain('#invite=test-invitation-token');
});

it('does not permit a fleet manager to deactivate themselves in the UI',async()=>{
  const user={id:'self',organisation_id:'org',name:'Manager',email:'manager@example.test',role:'fleet_manager' as const};
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json([{...user,is_active:true}])));
  render(<UserAdmin user={user}/>);
  expect(await screen.findByRole('button',{name:'Deactivate / revoke invitation'})).toBeDisabled();
});

it('reports missing maintenance integration instead of downloading an empty service report',async()=>{
  vi.stubGlobal('fetch',vi.fn(async()=>Response.json({error:'Maintenance service history is not available in this build'},{status:501})));
  render(<Reports/>);const actor=userEvent.setup();
  const buttons=screen.getAllByRole('button',{name:'CSV'});await actor.click(buttons[buttons.length-1]);
  expect(await screen.findByRole('alert')).toHaveTextContent('Maintenance service history is not available');
});

it('keeps pilots out of organisation administration, user administration and reports',async()=>{
  vi.stubGlobal('fetch',vi.fn(async(path:string)=>path.endsWith('/auth/me')?Response.json({user:{id:'pilot',organisation_id:'org',name:'Pilot',email:'pilot@example.test',role:'pilot'}}):Response.json({drones:[],pagination:{limit:20,offset:0,has_more:false}})));
  render(<App/>);await screen.findByRole('heading',{name:'Welcome, Pilot'});
  expect(screen.queryByRole('button',{name:'Organisation administration'})).toBeNull();
  expect(screen.queryByRole('button',{name:'User administration'})).toBeNull();
  expect(screen.queryByRole('button',{name:'Reports'})).toBeNull();
  expect(screen.getByRole('button',{name:'Missions'})).toBeInTheDocument();
});
