<?php

namespace Database\Seeders;

use App\Models\Customer;
use Illuminate\Database\Seeder;

// Alternative seeder declared in config.yml by T-DAT-02.2; DatabaseSeeder must not run then.
class DemoSeeder extends Seeder
{
    public function run(): void
    {
        Customer::query()->updateOrCreate(['email' => 'demo@clientes.test'], ['name' => 'Cliente Demo']);
    }
}
