<?php

namespace App\Http\Controllers;

use App\Models\Customer;

class DashboardController extends Controller
{
    public function __invoke()
    {
        return view('dashboard', [
            'count' => Customer::count(),
            'last' => Customer::latest('id')->first(),
        ]);
    }
}
