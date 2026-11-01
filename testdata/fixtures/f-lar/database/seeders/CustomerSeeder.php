<?php

namespace Database\Seeders;

use App\Models\Customer;
use Illuminate\Database\Seeder;

class CustomerSeeder extends Seeder
{
    public function run(): void
    {
        $customers = [
            ['name' => 'Ana Torres', 'email' => 'ana.torres@clientes.test'],
            ['name' => 'Bruno Díaz', 'email' => 'bruno.diaz@clientes.test'],
            ['name' => 'Carla Rojas', 'email' => 'carla.rojas@clientes.test'],
            ['name' => 'Diego Molina', 'email' => 'diego.molina@clientes.test'],
            ['name' => 'Elena Vargas', 'email' => 'elena.vargas@clientes.test'],
        ];
        foreach ($customers as $customer) {
            Customer::query()->updateOrCreate(['email' => $customer['email']], $customer);
        }
    }
}
