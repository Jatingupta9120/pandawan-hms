import { Tabs } from 'expo-router/js-tabs';
import { Pressable, Text, View } from 'react-native';

import { C, Icon, type IconName } from '@/components/ui';
import { useAuth } from '@/lib/auth';
import type { Role } from '@/lib/types';

/** Tab registry: which roles see which tab (owner sees all). Add tabs here. */
const TABS: { name: string; title: string; icon: IconName; roles: Role[] }[] = [
  { name: 'rooms', title: 'Rooms', icon: 'bed', roles: ['frontdesk'] },
  { name: 'reservations', title: 'Bookings', icon: 'calendar', roles: ['frontdesk'] },
  { name: 'guests', title: 'Guests', icon: 'people', roles: ['frontdesk'] },
  { name: 'kot', title: 'Kitchen', icon: 'restaurant', roles: ['kitchen'] },
  { name: 'menu', title: 'Menu', icon: 'list', roles: ['kitchen'] },
  { name: 'tasks', title: 'Tasks', icon: 'checkbox', roles: ['housekeeping', 'frontdesk'] },
  { name: 'billing', title: 'Billing', icon: 'receipt', roles: ['frontdesk'] },
  { name: 'owner', title: 'Overview', icon: 'stats-chart', roles: [] },
];

export default function TabsLayout() {
  const { can, staff, logout } = useAuth();
  return (
    <Tabs
      screenOptions={{
        tabBarActiveTintColor: C.primary,
        tabBarInactiveTintColor: C.faint,
        tabBarLabelStyle: { fontSize: 11, fontWeight: '600' },
        tabBarStyle: { borderTopColor: C.border, backgroundColor: C.card },
        headerStyle: { backgroundColor: C.card },
        headerShadowVisible: false,
        headerTitleAlign: 'left',
        headerTitleStyle: { fontSize: 18, fontWeight: '600', color: C.text },
        sceneStyle: { backgroundColor: C.bg },
        headerRight: () => (
          <Pressable
            onPress={() => void logout()}
            accessibilityLabel="Log out"
            style={{ paddingHorizontal: 16, flexDirection: 'row', alignItems: 'center', gap: 8 }}>
            <View style={{ alignItems: 'flex-end' }}>
              <Text style={{ fontSize: 13, fontWeight: '600', color: C.text }}>{staff?.name}</Text>
              <Text style={{ fontSize: 11, color: C.muted }}>The Pandawan Resort</Text>
            </View>
            <Icon name="log-out-outline" size={20} />
          </Pressable>
        ),
      }}>
      <Tabs.Screen name="index" options={{ href: null }} />
      {TABS.map((t) => (
        <Tabs.Screen
          key={t.name}
          name={t.name}
          options={{
            title: t.title,
            href: can(...t.roles) ? undefined : null,
            tabBarIcon: ({ color, focused }) => (
              <Icon name={(focused ? t.icon : `${t.icon}-outline`) as IconName} size={22} color={String(color)} />
            ),
          }}
        />
      ))}
    </Tabs>
  );
}
