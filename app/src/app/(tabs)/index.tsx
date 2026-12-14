import { Redirect } from 'expo-router';

import { useAuth } from '@/lib/auth';
import { HOME_FOR } from '@/lib/home';

export default function Home() {
  const { staff } = useAuth();
  if (!staff) return null;
  return <Redirect href={HOME_FOR[staff.role]} />;
}
