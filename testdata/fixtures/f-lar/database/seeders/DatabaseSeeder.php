<?php

namespace Database\Seeders;

use App\Models\Customer;
use App\Models\User;
use Illuminate\Database\Seeder;

class DatabaseSeeder extends Seeder
{
    /**
     * One user per role and a few customers. Camtidev also creates the test users of config.yml.
     */
    public function run(): void
    {
        User::query()->updateOrCreate(['email' => 'admin@f-lar.test'],
            ['name' => 'Administradora', 'password' => 'password', 'role' => 'admin']);
        User::query()->updateOrCreate(['email' => 'staff@f-lar.test'],
            ['name' => 'Personal', 'password' => 'password', 'role' => 'staff']);

        $this->call(CustomerSeeder::class);
    }
}
