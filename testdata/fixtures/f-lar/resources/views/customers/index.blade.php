@extends('layouts.app')
@section('title', 'Clientes')
@section('content')
<h1>Clientes</h1>
<a href="/customers/create">Nuevo cliente</a>
<table>
    <thead><tr><th>Nombre</th><th>Correo electrónico</th></tr></thead>
    <tbody>
    @foreach ($customers as $customer)
        <tr>
            <td><a href="{{ route('customers.show', $customer) }}">{{ $customer->name }}</a></td>
            <td>{{ $customer->email }}</td>
        </tr>
    @endforeach
    </tbody>
</table>
@endsection
